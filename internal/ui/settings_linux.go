//go:build linux && !qt

package ui

import (
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/Peritius/Nimbus/internal/config"
	"github.com/Peritius/Nimbus/internal/gtk"
	"github.com/Peritius/Nimbus/internal/i18n"
	"github.com/Peritius/Nimbus/internal/settingsform"
	"github.com/Peritius/Nimbus/internal/weather"
)

const (
	settingsWidth   = 460
	resultsMinH     = 92
	settingsSpacing = 10
	settingsChromeH = 120
	fontScaleSettle = 150 * time.Millisecond
)

var settingsOpen bool

func showSettings(cfg *config.Config, onFontScale func(int)) *config.Config {
	result := make(chan *config.Config, 1)
	if err := gtk.Invoke(func() { buildSettings(cfg, onFontScale, result) }); err != nil {
		return nil
	}
	return <-result
}

func buildSettings(cfg *config.Config, onFontScale func(int), result chan<- *config.Config) {
	if settingsOpen {
		result <- nil
		return
	}
	settingsOpen = true

	l := i18n.ParseLang(cfg.Language)
	ensureAppIcon()
	gtk.PreferDark(cfg.IconTheme)

	win := gtk.NewWindow(l.SettingsTitle(), settingsWidth, -1, false)
	win.SetBorder(14)

	done := false
	finish := func(nc *config.Config) {
		if done {
			return
		}
		done = true
		settingsOpen = false
		result <- nc
		win.Destroy()
	}
	win.OnDestroy(func() { finish(nil) })
	win.OnEscape(func() { finish(nil) })

	outer := gtk.NewVBox(settingsSpacing)
	win.Add(outer)

	page := gtk.NewVBox(settingsSpacing)
	gtk.PackStart(outer, gtk.NewScrolledPage(page, settingsMaxPageH()), true, true, 0)

	fields := settingsform.Build(cfg, l)

	var cityEntry, latEntry, lonEntry gtk.Entry
	radioGroups := map[settingsform.Key]gtk.RadioGroup{}
	var sliderObj gtk.Slider
	var comboObj gtk.Combo

	// Temporary containers for city group
	var cityBox uintptr
	var resultsBox uintptr

	for _, f := range fields {
		switch f.Key {
		case settingsform.KeyCity:
			cityEntry = gtk.NewEntry(f.Value)
			cityBox = gtk.NewVBox(8)

			row := gtk.NewHBox(6)
			gtk.SetHExpand(uintptr(cityEntry))
			gtk.PackStart(row, uintptr(cityEntry), true, true, 0)

			resultsBox = gtk.NewVBox(0)
			var searchBtn uintptr
			searchBtn = gtk.NewButton(f.Action, func() {
				query := cityEntry.Text()
				if query == "" {
					return
				}
				gtk.SetSensitive(searchBtn, false)
				go func() {
					found, err := weather.SearchCity(query, l.String())
					gtk.Invoke(func() {
						gtk.SetSensitive(searchBtn, true)
						gtk.ClearContainer(resultsBox)
						if err != nil || len(found) == 0 {
							gtk.PackStart(resultsBox, gtk.NewText(l.NoResults()), false, false, 0)
							gtk.ShowAll(resultsBox)
							return
						}
						for _, g := range found {
							g := g
							label := fmt.Sprintf("%s, %s (%.4f, %.4f)", g.Name, g.Country, g.Latitude, g.Longitude)
							gtk.PackStart(resultsBox, gtk.NewListRow(label, func() {
								cityEntry.SetText(g.Name)
								latEntry.SetText(fmt.Sprintf("%.4f", g.Latitude))
								lonEntry.SetText(fmt.Sprintf("%.4f", g.Longitude))
							}), false, false, 0)
						}
						gtk.ShowAll(resultsBox)
					})
				}()
			})
			gtk.PackStart(row, searchBtn, false, false, 0)
			gtk.PackStart(cityBox, row, false, false, 0)
			gtk.PackStart(cityBox, gtk.NewScrolled(resultsBox, resultsMinH), false, false, 0)

		case settingsform.KeyLat:
			latEntry = gtk.NewEntry(f.Value)
		case settingsform.KeyLon:
			lonEntry = gtk.NewEntry(f.Value)
			// End of city group
			coords := gtk.NewHBox(6)
			gtk.PackStart(coords, gtk.NewCell(l.LatLabel(), gtk.AlignStart), false, false, 0)
			gtk.SetHExpand(uintptr(latEntry))
			gtk.PackStart(coords, uintptr(latEntry), true, true, 0)
			gtk.PackStart(coords, gtk.NewCell(l.LonLabel(), gtk.AlignStart), false, false, 0)
			gtk.SetHExpand(uintptr(lonEntry))
			gtk.PackStart(coords, uintptr(lonEntry), true, true, 0)
			gtk.PackStart(cityBox, coords, false, false, 0)

			gtk.PackStart(page, gtk.NewFrame(f.Group, cityBox), false, false, 0)

		case settingsform.KeyUnits, settingsform.KeyPressure, settingsform.KeyWind, settingsform.KeyTheme, settingsform.KeyLanguage:
			labels := make([]string, len(f.Options))
			for i, opt := range f.Options {
				labels[i] = opt.Label
			}
			group := gtk.NewRadioGroup(labels, f.Active)
			radioGroups[f.Key] = group
			rBox := gtk.NewHBox(12)
			for _, b := range group {
				gtk.PackStart(rBox, b, false, false, 0)
			}
			gtk.PackStart(page, gtk.NewFrame(f.Label, rBox), false, false, 0)

		case settingsform.KeyFontScale:
			sliderObj = gtk.NewSlider(f.Min, f.Max, f.Active)
			readout := gtk.NewCell(fmt.Sprintf("%d%%", f.Active), gtk.AlignEnd)
			pending, settling := f.Active, false
			sliderObj.OnChange(func(v int) {
				gtk.SetLabel(readout, fmt.Sprintf("%d%%", v))
				if onFontScale == nil {
					return
				}
				pending = v
				if settling {
					return
				}
				settling = true
				gtk.After(fontScaleSettle, func() {
					settling = false
					onFontScale(pending)
				})
			})
			sBox := gtk.NewHBox(8)
			gtk.SetHExpand(uintptr(sliderObj))
			gtk.PackStart(sBox, uintptr(sliderObj), true, true, 0)
			gtk.PackStart(sBox, readout, false, false, 0)
			gtk.PackStart(page, gtk.NewFrame(f.Label, sBox), false, false, 0)

		case settingsform.KeyInterval:
			labels := make([]string, len(f.Options))
			for i, opt := range f.Options {
				labels[i] = opt.Label
			}
			comboObj = gtk.NewCombo(labels, f.Active)
			gtk.PackStart(page, gtk.NewFrame(f.Label, uintptr(comboObj)), false, false, 0)
		}
	}

	saveBtn := gtk.NewButton(l.SaveBtn(), func() {
		values := map[settingsform.Key]string{
			settingsform.KeyCity:      cityEntry.Text(),
			settingsform.KeyLat:       latEntry.Text(),
			settingsform.KeyLon:       lonEntry.Text(),
			settingsform.KeyFontScale: strconv.Itoa(sliderObj.Value()),
			settingsform.KeyInterval:  strconv.Itoa(comboObj.Active()),
		}
		for k, g := range radioGroups {
			values[k] = strconv.Itoa(g.Active())
		}
		nc := settingsform.Adopt(cfg, values, settingsform.ActionSave)
		finish(nc)
	})
	cancelBtn := gtk.NewButton(l.CancelBtn(), func() { finish(nil) })
	delBtn := gtk.NewButton(l.DeleteCfgBtn(), func() {
		nc := settingsform.Adopt(cfg, nil, settingsform.ActionReset)
		finish(nc)
	})

	buttons := gtk.NewHBox(8)
	gtk.PackStart(buttons, saveBtn, true, true, 0)
	gtk.PackStart(buttons, cancelBtn, true, true, 0)
	gtk.PackStart(buttons, delBtn, true, true, 0)
	gtk.PackStart(outer, buttons, false, false, 0)

	win.ShowAll()
}

func settingsMaxPageH() int {
	x, y, ok := gtk.PointerPosition()
	if !ok {
		return 0
	}
	area, ok := gtk.WorkAreaAt(x, y)
	if !ok {
		return 0
	}
	h := area.H - settingsChromeH
	if h < resultsMinH {
		return 0
	}
	return h
}
