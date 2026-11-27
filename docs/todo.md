# TODO (открытые задачи и идеи)

Единственный список задач. Всё, что не делается сейчас, — сюда.
Контекст решений — `architecture.md`, пользовательское поведение — `product.md`.

## В работе

(пусто)

## Очередь

(пусто)

- [ ] **Wayland: панель у края, рядом с курсором.** Сейчас `panelspec.Origin`
      отдаёт абсолютные координаты, и для X11 с XWayland это верно: `move()` там
      работает. Под нативным Wayland клиент не может поставить toplevel, и
      `move()` молча игнорируется — панель открывается там, куда её положил
      композитор, а `OnMove` не срабатывает никогда.
      Путь, который не трогает X11: оставить `Origin` как есть и добавить рядом
      «якорь» — сторону рабочей области (top/bottom + left/right) и отступ.
      Угол уже выбирается по курсору, так что якорь выводится из того же
      решения. Применять его через layer-shell: `gtk-layer-shell` для GTK 3 и
      `LayerShellQt` для Qt 6. Обе — новые зависимости, поэтому сначала
      проверить, что реально даёт Xwayland (в VM панель идёт через него и
      позиционируется верно), и только потом решать, стоит ли нативная
      поддержка цены. Протокол поддерживают KWin и wlroots-композиторы; Mutter
      в GNOME — нет, там останется позиция от композитора.
      Чего не будет: точных координат. Под Wayland их нет ни у клиента, ни у
      нас; запоминать можно угол и монитор.
      Критерий: под Plasma на нативном Wayland панель открывается в углу рабочей
      области рядом с курсором, перетаскивание либо меняет угол, либо не
      предлагается; под X11 и XWayland поведение прежнее.

- [ ] **README:** интервал в примере конфига (10 → 5 после шага 5); GNOME без
      расширения AppIndicator иконки не покажет; на Wayland позиция панели не
      запоминается (обе сборки); Qt-сборка: темы нет на Qt < 6.8, sticky только
      в GTK.

### P3 — чистка и тесты

- [x] Тесты `icons`/`fonts`/`i18n`: валидный PNG нужного размера, непустой
      глиф, все строки непустые для en/uk.
- [x] Мёртвый i18n очищен.
- [x] `weather.DetectLocation` удален.
- [x] Общий `http.Client` + `io.LimitReader` в `internal/weather/weather.go`.

## Не делаем (осознанно)

- **Пиксельная идентичность.** Гарантируется одинаковый состав, порядок, подписи
  и метрики; отступы рисует тулкит.
- **Тема на Qt < 6.8 через `QPalette`.** Дала бы паритет, но убила бы
  нативность, ради которой Qt-сборка существует.
- **Sticky в Qt.** X11 — только через xcb (новая зависимость), Wayland — правило
  KWin. Документируем как ограничение.
- **Переписывание на другой язык.** Дублирование создают три тулкита, а не Go.
- **Один Qt на всё.** Потеря нативности в GNOME и Qt в Windows-сборке.
- **Явная поддержка openSUSE.** Поддерживаемые платформы — Windows и на Linux
  Debian/Ubuntu, Fedora, Arch. RPM-пакеты не содержат Fedora-специфики и на
  openSUSE обычно ставятся, но этого никто не проверяет: раздел `zypper` из
  README убран, openSUSE-баги чинятся только если воспроизводятся на одной из
  трёх основных систем.

## Готово

- 2026-11-28 — тесты P3 (`icons`, `fonts`, `i18n`): добавлены юнит-тесты для шрифтов (`fonts.Glyph` проверяет непустые видимые глифы), локализации (`i18n` проверяет непустоту всех строк для EN и UK) и иконок.
- 2026-11-28 — иконка трея: `icons.MakeIcon` переписан на vector/opentype рендеринг (аналогично `fonts.Glyph`) вместо растрового `basicfont.Face7x13` с nearest-апскейлом, убрано мыло на Linux. Учтены параметры темы (`dark`, `light`, `auto`) и цвета по температуре. Добавлены юнит-тесты в `internal/icons`.
- 2026-11-28 — чистка кода (P3): из `internal/i18n` удалены неиспользуемые методы локализации, в `internal/weather/weather.go` внедрен общий безопасный `http.Client` с `io.LimitReader` (ограничение до 1 МБ на ответы API).
- 2026-11-28 — шаг 5 плана A: `internal/settingsform` — общая модель формы настроек. Правила полей, опций, чтения и сохранения убраны из четырех рендереров (`internal/ui/settings_linux.go`, `internal/qt/settings_linux.go`, `internal/ui/settings_windows.go`, `internal/webui/webui.go`) и собраны в `internal/settingsform` с полным тестовым покрытием. Интервалы получили единый локализованный список, дефолт интервала переведен на 5 минут. `internal/webui` сжат до легкой заглушки (~50 строк), старые шаблоны удалены. В `dist/*.desktop` добавлен `StartupWMClass`.
- 2026-11-27 — шаг 4 плана A: `panelctl` на Qt и Windows, About, проверка
  C-API. Оба оставшихся бэкенда отдают `Up`/`Show`/`Update`/`Close`; Win32
  `Show` ждёт создания окна, а обновление приходит через `wmRefresh` готовыми
  строками вместо чтения кеша. Логотип переехал в `internal/appicon` и
  передаётся в Qt About байтами PNG. Добавлен `internal/qt/apitest`: тест
  сверяет имена из `qtshim/shim.h` с привязками `load_linux.go`, поэтому
  опечатка ловится обычным `go test` на любой платформе, а не паникой при
  старте Qt.
- 2026-11-27 — шаг 3 плана A: `internal/panelctl`. Жизненный цикл панели
  (ожидание первого фетча с 5-секундным fallback, toggle, отмена, подписка на
  `weather.UpdateCh`) собран в один пакет; бэкенд отдаёт `Up`/`Show`/`Update`/
  `Close`. GTK переведён. Qt обновляет таблицу на месте через
  `nimbus_qt_forecast_update`/`Panel::setDays` — окно больше не мигает и не
  отпрыгивает к сохранённой позиции. Удалено мёртвое `gui.Forecast.Interval`.
  Гонки в `internal/tray` закрыты: `cfg` и последнее показание —
  `atomic.Pointer` со снимками, `refreshCancel`/`fetchErrors` под мьютексами,
  язык выводится из снимка конфига.
- 2026-11-24 — границы платформ. Поддерживаемые: Windows и на Linux
  Debian/Ubuntu, Fedora, Arch. Для Arch добавлены `dist/arch/nimbus-gtk` и
  `dist/arch/nimbus-qt` с PKGBUILD: `makepkg -si` собирает из тега и ставит
  бинарь, `.desktop`, иконку и лицензии. Цель `make arch-*` подставляет
  `pkgver` из `git describe`. openSUSE из README убран, Wayland-позиция
  вынесена в план (P2).
- 2026-11-24 — шаг 2 плана A: позиция панели считается в Go. `panelspec.Origin`
  и `panelspec.WorkArea` заменили три копии арифметики — GTK
  (`panelOrigin`/`corner`/`clampToArea`/`inside`/`rememberedArea`), Win32
  (`panelCorner`/`clampToWork`/`pointerWork`/`rememberedWork`) и C++
  (`Panel::place`). Qt получил `nimbus_qt_forecast_size`, `nimbus_qt_pointer`,
  `nimbus_qt_monitor_at` и `show`, который только `move`; панель больше не
  прыгает к сохранённой позиции при пересоздании. Тесты переехали в
  `internal/panelspec/origin_test.go`; `internal/ui/settings_linux_test.go`
  удалён.
- 2026-11-18 — шаг 1 плана A: `internal/panelspec`. Метрики панели (ширина,
  отступы, зазоры, кегли, толщины правил, `NumCols`/`ColCond`) живут в одном
  пакете; GTK собирает из них CSS, Win32 читает напрямую, Qt получает их
  аргументами `nimbus_qt_forecast_begin`. Устранены расхождения `pagePadTop`
  (4 vs 6) и толщины правила (2 vs 1). Высоты при 96 DPI: GTK 278, Win32 270 —
  остаток целиком из метрик шрифта (Pango 21 px на строку против GDI 20).
- 2026-11-17 — нулевой шаг: `test(weather): cover the forecast cache`
  (`514a8ec`), `chore(weather): drop the unused Emoji helper` (`f11b13a`),
  удалён устаревший `stash@{0}`.
- 2026-11-17 — CI (`cb2d760`): job `test-linux-qt` в `ubuntu:22.04`
  (`make shim`, `go vet/test/build -tags qt`, проверка glibc ≤ 2.34) вместо шага
  `go build -tags qt ... || echo "skipping"`; `go test -race` отдельным шагом.
  Прогон `-race` на Fedora VM чистый; Qt-job в Actions ещё не запускалась.
- 2026-11-17 — документация: `architecture.md`, `product.md`, `todo.md`,
  `history.md`.
