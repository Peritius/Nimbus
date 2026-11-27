//go:build linux && qt

package qt

import (
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/Peritius/Nimbus/internal/config"
	"github.com/Peritius/Nimbus/internal/i18n"
	"github.com/Peritius/Nimbus/internal/settingsform"
	"github.com/Peritius/Nimbus/internal/weather"
)

const resultsMinH = 92
const fontScaleSettle = 150 * time.Millisecond

// settingsOpen is read and written only on the Qt thread.
var settingsOpen bool

func (backend) Settings(cfg *config.Config, onFontScale func(int)) *config.Config {
	result := make(chan *config.Config, 1)
	if !invoke(func() { buildForm(cfg, onFontScale, result) }) {
		return nil
	}
	return <-result
}

func buildForm(cfg *config.Config, onFontScale func(int), result chan<- *config.Config) {
	if settingsOpen {
		result <- nil
		return
	}
	settingsOpen = true

	l := i18n.ParseLang(cfg.Language)
	fields := settingsform.Build(cfg, l)

	values := map[settingsform.Key]string{}
	var found []weather.GeoResult
	scalePending, scaleSettling := cfg.FontScale, false

	var id uint64
	id = register(&window{
		field: func(key int64, value string) { values[settingsform.Key(key)] = value },
		event: func(code, a, b int64) {
			switch code {
			case evSearch:
				gtkKey := int64(settingsform.KeyCity) // reuse key
				qtFormReport(gtkKey)
				query := values[settingsform.KeyCity]
				if query == "" {
					return
				}
				qtFormEnable(gtkKey, 0)
				go func() {
					res, err := weather.SearchCity(query, l.String())
					if err != nil {
						log.Printf("qt: city search failed: %v", err)
					}
					invoke(func() {
						qtFormEnable(gtkKey, 1)
						qtFormListClear(int64(settingsform.KeyResults))
						found = res
						if err != nil || len(res) == 0 {
							found = nil
							qtFormListAdd(int64(settingsform.KeyResults), l.NoResults())
							return
						}
						for _, g := range res {
							qtFormListAdd(int64(settingsform.KeyResults), fmt.Sprintf("%s, %s (%.4f, %.4f)",
								g.Name, g.Country, g.Latitude, g.Longitude))
						}
					})
				}()

			case evPick:
				if int(b) < 0 || int(b) >= len(found) {
					return
				}
				g := found[b]
				qtFormSet(int64(settingsform.KeyCity), g.Name)
				qtFormSet(int64(settingsform.KeyLat), fmt.Sprintf("%.4f", g.Latitude))
				qtFormSet(int64(settingsform.KeyLon), fmt.Sprintf("%.4f", g.Longitude))

			case evSlide:
				if onFontScale == nil {
					return
				}
				scalePending = int(b)
				if scaleSettling {
					return
				}
				scaleSettling = true
				time.AfterFunc(fontScaleSettle, func() {
					invoke(func() {
						scaleSettling = false
						v := scalePending
						go onFontScale(v)
					})
				})

			case evAction:
				settingsOpen = false
				drop(id)
				var action settingsform.Action
				switch int(a) {
				case actionSave:
					action = settingsform.ActionSave
				case actionReset:
					action = settingsform.ActionReset
				default:
					action = settingsform.ActionCancel
				}
				result <- settingsform.Adopt(cfg, values, action)
			}
		},
	})

	qtFormBegin(l.SettingsTitle())

	var currentGroup string
	for _, f := range fields {
		if f.Group != currentGroup {
			currentGroup = f.Group
			qtFormGroup(currentGroup)
		}
		switch f.Kind {
		case settingsform.Text:
			qtFormText(int32(f.Key), f.Label, f.Value, f.Action)
		case settingsform.List:
			qtFormList(int32(f.Key), resultsMinH)
		case settingsform.Choice:
			if f.Key == settingsform.KeyTheme && !canTheme() {
				log.Print("qt: this Qt cannot switch colour scheme per application (needs 6.8); the theme option is not offered")
				continue
			}
			qtFormChoice(int32(f.Key), f.Label)
			for i, opt := range f.Options {
				qtFormOption(opt.Label, b2i(i == f.Active))
			}
		case settingsform.Combo:
			qtFormCombo(int32(f.Key), f.Label)
			for i, opt := range f.Options {
				qtFormOption(opt.Label, b2i(i == f.Active))
			}
		case settingsform.Slider:
			qtFormSlider(int32(f.Key), f.Label, int32(f.Min), int32(f.Max), int32(f.Active))
		}
	}
	qtFormGroup("") // close last group

	qtFormButtons(l.SaveBtn(), l.CancelBtn(), l.DeleteCfgBtn())
	qtFormShow(id, eventTramp, fieldTramp)
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}
