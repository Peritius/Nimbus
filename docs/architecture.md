# Архитектура Nimbus

Десктопный трей-информер погоды: один Go-процесс, три нативных рендерера,
две Linux-сборки и одна Windows. Ядро (конфиг, сеть, i18n, трей) общее для всех.

## Стек

| Компонент | Выбор |
|---|---|
| Язык | Go 1.26.5, статические бинарники |
| Сборка | `CGO_ENABLED=0` везде, кроме Qt-shim |
| Трей | `fyne.io/systray` v1.12.2 (на Linux — `org.kde.StatusNotifierItem` через D-Bus) |
| GTK | `internal/gtk` — purego v0.10.2, `dlopen` libgtk-3 в рантайме, без cgo и заголовков |
| Qt | `qtshim/` — C++/cgo, вложенный модуль, собирается в `libnimbusqt.so`, вшивается в бинарь |
| Windows MPI | `github.com/lxn/win`, GDI-рисование |
| Шрифты/иконки | `golang.org/x/image` (Weather Icons TTF, opentype), `internal/appicon` (PNG) |
| Конфиг | JSON в `os.UserConfigDir()/Nimbus/`, атомарная запись |
| Локализация | `internal/i18n`, EN и UK |

## Продукты

| Бинарь | Окна | Зависимости |
|---|---|---|
| `nimbus.exe` | Win32/GDI | нет |
| `nimbus-gtk` | GTK3 | libgtk-3 в системе (иначе — заглушка/ошибка) |
| `nimbus-qt` | Qt6 | libnimbusqt.so внутри бинаря, Qt6 в системе |

Взаимоисключение тулкитов держится тегами сборки: `internal/ui/*gtk*` и
`internal/tray/toolkit_gtk.go` под `!qt`, Qt-часть под `qt`. GTK-бинарь не может
загрузить Qt, Qt-бинарь — не тянет `internal/gtk` вовсе.

## Контракт бэкендов (`internal/gui`)

`Backend` описан на уровне задач, а не виджетов:

```go
type Backend interface {
    Name() string
    Settings(cfg *config.Config, onFontScale func(int)) *config.Config
    Forecast(req Forecast)   // возвращается сразу, данные тянет сам
    About(theme string)
    Error(title, message string)
}
```

Правила, которые нельзя нарушать:

- **Никаких координат, размеров и типов контролов через границу.** Иначе
  абстракция превращается в «ещё один тулкит», который надо реализовывать трижды.
- **Любой метод можно звать из любой горутины.** Бэкенд сам маршалит в свою
  очередь (`gtk.Invoke`, `qt.invoke`).
- **`Forecast` не блокирует**: вызывающий — единственный диспетчер меню трея.
- `Forecast.OnMove` зовётся только при реальном перетаскивании (см. комментарий в
  `gui.go`: нужен и handoff в move-loop, и отличие конечной позиции от начальной —
  иначе клик или отменённый Escape затирают позицию).
- `Looper` реализует только тот бэкенд, который владеет своим event loop: Qt.
  У GTK цикл принадлежит процессу (`internal/tray`), у Win32 — свой message loop
  в `tray`.

Выбор бэкенда — `Factory{Name, Rank, Probe, Open}` + `Register` из `init()` в
файле под build tag. `NIMBUS_GUI_BACKEND` форсирует имя и **отключает probe**:
если форсированный бэкенд не открылся, возвращается `nullBackend`, а не другой
рендерер — иначе баг-репорт «показывает не то» невозможно воспроизвести.

## Потоки

- GTK: `gtk_init` и `gtk_main` на одном OS-thread (`runtime.LockOSThread` до
  `Init`). Любой вызов GTK — через `gtk.Invoke`.
- Qt: то же самое для `QApplication`; вход — `nimbus_qt_invoke`.
- Трей живёт на своей D-Bus горутине systray.
- Панель и форма не держат мьютексов трея: `cfg` и последнее показание —
  `atomic.Pointer`, читатель берёт снимок и работает с ним; писатель копирует,
  меняет копию и публикует. Диск пишется под `cfgMu`, но читатели его не ждут.

## Панель прогноза (`internal/panelctl`)

Жизненный цикл панели — не бэкендная задача. `panelctl` решает, когда показать,
обновить и закрыть; рендерер отвечает только на вопросы тулкита:

```go
type Renderer interface {
    Up() bool
    Show(Spec)
    Update([]weather.DailyForecast)
    Close()
}
```

- `Up` зовётся на клике, до всякой сети: рендерер отвечает, стоит ли панель на
  экране, и заодно снимает якорь по курсору. Сэмплировать указатель после
  фетча нельзя — за десять секунд он уедет на другой монитор.
- Ожидание первого фетча (кэш → `weather.UpdateCh` → таймаут 5 с → прямой
  запрос), toggle, отмена и подписка на обновления живут здесь, а не в трёх
  копиях.
- Состояния `closed`/`opening`/`open` и номер поколения: клик во время
  `opening` — отмена, а не второе открытие. `showMu` сериализует `Show` и
  `Close`, иначе отменённое открытие закрыло бы уже новую панель.
- `Update` обязан менять строки на месте. Пересоздание окна — это то, из-за
  чего панель мигала и отпрыгивала к сохранённой позиции.
- Все три рендерера переведены: GTK и Qt перерисовывают таблицу внутри того же
  окна, Win32 кладёт строки в `wmRefresh` и перерисовывает буфер. Win32 `Show`
  ждёт появления окна, потому что `panelctl` считает панель открытой сразу по
  возвращении и может позвать `Update`.

## Qt-shim

`qtshim/shim.cpp` — не биндинг, а сам UI: виджеты, layout, палитра, event loop.
`shim.h` объявляет C-API, `internal/qt/load_linux.go` привязывает 34 имени через
purego из вшитой `.so` (пишется во временный файл и грузится). Совпадение имён
проверяет `internal/qt/apitest`: он читает оба файла как текст и сравнивает
множества, поэтому опечатка в строке привязки падает обычным `go test`, а не
паникой при старте на машине с Qt.

- Никакого `Q_OBJECT`/moc: сигналы подключаются лямбдами, иначе `go build` не
  смог бы собрать shim одним шагом.
- События идут обратно колбэком: `CLOSED`, `MOVED`, `ACTION`, `SEARCH`, `PICK`,
  `SLIDE`.
- Тема применяется `QStyleHints::colorScheme` — только Qt ≥ 6.8;
  `nimbus_qt_can_theme` сообщает, умеет ли сборка.
- About рисует тот же wordmark, что GTK и Win32: PNG приходит из
  `internal/appicon` аргументами `nimbus_qt_about`, Qt декодирует его сам.
- Метрики панели приходят из `internal/panelspec` аргументами
  `nimbus_qt_forecast_begin`: тот же пакет, из которого GTK собирает CSS, а
  Win32 берёт константы. Структуры через границу не ходят — см. шапку `shim.h`.
- Позиция панели считается в `internal/panelspec` (`Origin`, `WorkArea`) и
  приходит в shim готовой: C++ только `move` и `show`. Третья копия
  `Panel::place` удалена шагом 2.
- Обновление — `nimbus_qt_forecast_update`: `Panel::setDays` сносит таблицу из
  `QGridLayout` и строит новую в том же окне. Окно не пересоздаётся, поэтому
  не мигает и не теряет позицию.

## Трей

`systray` даёт меню: **7-day Forecast**, **Settings…**, **About**, **Quit**.
Обновление — не пункт меню, а внутренний тикер: `startRefreshLoop` +
`weather.UpdateCh`.

- Иконка — температура числом, перерисовывается при смене данных и при движении
  слайдера масштаба шрифта (с задержкой 150 мс).
- На Linux в трей отдаётся PNG (не ICO: StatusNotifierItem декодирует байты сам,
  а pure-Go реализации знают только PNG), на Windows — ICO из нескольких кадров.
- Тултип: температура, ощущается, влажность, ветер, давление, состояние.

## Данные

Open-Meteo, два запроса (current и daily 7 дней) + геокодинг для поиска города.
`weather.Store`/`Cached` — кэш по координатам, `UpdateCh` — широковещательный
сигнал «данные обновились» для панели и трея. `FetchedAt` пишется при сохранении.

`config.Config` — плоский JSON: координаты и имя города, `update_interval`
(минуты), единицы (`celsius`/`fahrenheit`), давление (`hpa`/`mmhg`/`inhg`),
ветер (`ms`/`kmh`), `icon_theme` (`auto`/`dark`/`light`), язык, масштаб шрифта,
позиция панели (`forecast_x`/`forecast_y`, nil — «никогда не двигали»).

Маппинг «значение в конфиге ↔ пункт в форме» — `internal/config/options.go`
(`Index`, `Pick`, `ParseCoord`), общий для всех трёх форм. Раньше он был скопирован
в каждую и разъехался (обрезка пробелов в координатах на Windows).

## Сборка

`Makefile`:

| Цель | Результат |
|---|---|
| `build` | `build/nimbus.exe` (Windows) |
| `gtk` / `build-linux` | `build/nimbus-gtk` |
| `shim` | `internal/qt/libnimbusqt.so` (нужен `qmake6` + Qt 6 dev) |
| `qt` | `build/nimbus-qt` (сначала `shim`) |
| `deb-gtk`, `deb-qt`, `rpm-gtk`, `rpm-qt` | пакеты в `dist/` |

`.so` не в git. `internal/qt` под тегом `qt`, поэтому обычный `go build` не
требует ни C++ компилятора, ни Qt.

Qt-сборка делается в `ubuntu:22.04`, чтобы floor был glibc 2.34 / GLIBCXX 3.4 —
это покрывает Ubuntu 22.04, Debian 12, RHEL 9 и Fedora. Release-job измеряет
floor через `objdump` и падает, если он вырос.

Поддерживаемые платформы: Windows и, на Linux, Debian/Ubuntu, Fedora и Arch.
Это то, что собирается и проверяется. Пакеты не содержат ничего
дистрибутив-специфичного, поэтому на RHEL, Rocky, openSUSE и прочих они обычно
ставятся, но это не проверяется и не чинится.

## Ограничения платформ

| Ограничение | Причина |
|---|---|
| GNOME без расширения AppIndicator иконки не покажет | systray говорит на `org.kde.StatusNotifierItem`; Ubuntu ставит расширение, Fedora GNOME — нет |
| Wayland: позиция панели не запоминается | клиент не знает координат своего toplevel, оба чтения дают (0,0) → «не двигали»; план — якорь через layer-shell, см. `todo.md`, P2 |
| Sticky-панель только в GTK | `gtk_window_stick`; в Qt это `_NET_WM_DESKTOP` через xcb или правило KWin |
| Тема окон Qt недоступна на Qt < 6.8 | `QStyleHints::colorScheme` появился в 6.8; ручная `QPalette` убила бы нативность |
