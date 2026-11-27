// Package settingsform is the settings window as data: which fields it has, in
// which order, under which captions, and what each value means to the
// configuration.
//
// There are four renderers - GTK, Qt, Win32 and the browser stub - and before
// this package each of them carried its own copy of that knowledge. The copies
// drifted the way copies do: an unrecognised stored value picked a different
// option, coordinates were trimmed on one platform and not another, and a
// default interval that no dropdown offered was silently rewritten on the first
// save. None of that is a drawing problem, so none of it belongs in a renderer.
//
// What a Field deliberately does NOT carry: coordinates, sizes, widget types.
// Those are the toolkit's business, and the gui.Backend seam was drawn at the
// level of tasks for the same reason. A renderer walks Build's list, draws
// whatever its toolkit calls a text box or a radio row, and reports the values
// back as text; Adopt is the only place that knows what they mean.
package settingsform

import (
	"fmt"
	"log"
	"strconv"

	"github.com/Peritius/Nimbus/internal/config"
	"github.com/Peritius/Nimbus/internal/i18n"
)

// Kind is the sort of control a field asks for. The names are the vocabulary
// every toolkit has; a renderer is free to map them onto whatever it likes.
type Kind int

const (
	Text Kind = iota
	// List is a read-only result list. Only the city search uses it, and only
	// its rows matter: choosing one is a PICK event, not a value to save.
	List
	Choice
	Combo
	Slider
)

// Key identifies a field across the boundary. The numbers are handed to the Qt
// shim as opaque integers, so they matter only in that they are distinct - but
// they are also the Win32 control ids, which is why they start at 1 rather than
// at zero.
type Key int

const (
	KeyCity Key = iota + 1
	KeyResults
	KeyLat
	KeyLon
	KeyUnits
	KeyPressure
	KeyWind
	KeyTheme
	KeyLanguage
	KeyFontScale
	KeyInterval
)

// Option is one alternative in a Choice or Combo: the caption the user reads
// and the value the configuration stores.
type Option struct {
	Label string
	Value string
}

// Field is one row of the form.
//
// Value is the initial text for Text and the stored value for Choice and Combo;
// Active is the selected index for Choice and Combo and the current number for
// Slider. A renderer that cannot show a field simply does not report it, and
// Adopt then keeps what the configuration already had - which is what lets Qt
// hide the theme switch below 6.8 without overwriting a preference set on a
// build that could show it.
type Field struct {
	Key     Key
	Group   string
	Kind    Kind
	Label   string
	Value   string
	Options []Option
	Active  int
	Min     int
	Max     int
	Action  string
}

// Action is how the user left the window.
type Action int

const (
	ActionCancel Action = iota
	ActionSave
	ActionReset
)

// Intervals is what the update-interval dropdown offers, in minutes and in the
// order it offers them. The default is the first entry, so the value a fresh
// configuration stores is one the dropdown can actually show.
var Intervals = []int{5, 30, 60, 720, 1440}

// IntervalIndex is the position of a stored interval, or the first option when
// the stored value is not one of the offered ones.
func IntervalIndex(minutes int) int {
	for i, m := range Intervals {
		if m == minutes {
			return i
		}
	}
	return 0
}

// Build describes the form for this configuration and language. The order is
// the order it is drawn in; a non-empty Group means "the fields with this
// caption belong together", and an empty one closes the previous group.
func Build(cfg *config.Config, l i18n.Lang) []Field {
	city := l.CityLabel()
	return []Field{
		{Key: KeyCity, Group: city, Kind: Text, Value: cfg.CityName, Action: l.SearchBtn()},
		{Key: KeyResults, Group: city, Kind: List},
		{Key: KeyLat, Group: city, Kind: Text, Label: l.LatLabel(), Value: fmt.Sprintf("%.4f", cfg.Latitude)},
		{Key: KeyLon, Group: city, Kind: Text, Label: l.LonLabel(), Value: fmt.Sprintf("%.4f", cfg.Longitude)},

		choice(KeyUnits, l.TemperatureGroup(), cfg.Units, []Option{
			{l.Celsius(), "celsius"},
			{l.Fahrenheit(), "fahrenheit"},
		}),
		choice(KeyPressure, l.PressureGroup(), cfg.PressureUnit, []Option{
			{l.HPa(), "hpa"},
			{l.MmHg(), "mmhg"},
			{l.InHg(), "inhg"},
		}),
		choice(KeyWind, l.WindGroup(), cfg.WindUnit, []Option{
			{l.WindMS(), "ms"},
			{l.WindKMH(), "kmh"},
		}),
		choice(KeyTheme, l.ThemeGroup(), cfg.IconTheme, []Option{
			{l.ThemeAuto(), "auto"},
			{l.ThemeDark(), "dark"},
			{l.ThemeLight(), "light"},
		}),
		choice(KeyLanguage, l.LanguageGroup(), cfg.Language, []Option{
			{"English", "en"},
			{"Українська", "uk"},
		}),

		{Key: KeyFontScale, Kind: Slider, Label: l.FontScaleGroup(), Active: cfg.FontScale, Min: 1, Max: 100},

		{Key: KeyInterval, Kind: Combo, Label: l.UpdateInterval(),
			Options: intervalOptions(l), Active: IntervalIndex(cfg.UpdateInterval)},
	}
}

func choice(key Key, label, current string, options []Option) Field {
	return Field{
		Key:     key,
		Kind:    Choice,
		Label:   label,
		Value:   current,
		Options: options,
		Active:  indexOf(current, options),
	}
}

func indexOf(value string, options []Option) int {
	for i, o := range options {
		if o.Value == value {
			return i
		}
	}
	return 0
}

func intervalOptions(l i18n.Lang) []Option {
	out := make([]Option, len(Intervals))
	for i, m := range Intervals {
		out[i] = Option{Label: l.IntervalLabel(m), Value: strconv.Itoa(m)}
	}
	return out
}

// Adopt turns what a renderer reported into the configuration to keep, or nil
// for "change nothing".
//
// Every value arrives as text, because that is all the field callback can
// carry. The parsing is deliberately forgiving in one direction only: a field
// that was not reported, or reports something unreadable, keeps what the
// configuration already had rather than writing a default over a setting the
// user never touched. That is why this does not simply call config.Pick - an
// out-of-range index there would select the first option, which is how a hidden
// theme switch could overwrite a preference.
func Adopt(cfg *config.Config, values map[Key]string, action Action) *config.Config {
	switch action {
	case ActionReset:
		// Logged the way every backend logged it: Delete advances the reset
		// counter either way, so a failure here leaves the user believing the
		// configuration is gone when the file is still on disk.
		if err := config.Delete(); err != nil {
			log.Printf("settings: deleting the configuration failed: %v", err)
		}
		return config.Default()

	case ActionSave:
		nc := *cfg
		for _, f := range Build(cfg, i18n.ParseLang(cfg.Language)) {
			v, ok := values[f.Key]
			if !ok {
				continue
			}
			switch f.Kind {
			case Text:
				switch f.Key {
				case KeyLat:
					nc.Latitude = config.ParseCoord(v, cfg.Latitude)
				case KeyLon:
					nc.Longitude = config.ParseCoord(v, cfg.Longitude)
				default:
					nc.CityName = v
				}
			case Choice, Combo:
				if stored, ok := pick(v, f.Options); ok {
					assign(&nc, f.Key, stored)
				}
			case Slider:
				if n, err := strconv.Atoi(v); err == nil {
					nc.FontScale = n
				}
			}
		}
		// The error is logged rather than swallowed: Save has several ways to
		// fail now that it writes through a temp file, and a silent failure means
		// the user's settings are gone on the next start with nothing to explain
		// it.
		if err := nc.Save(); err != nil {
			log.Printf("settings: could not save the configuration: %v", err)
		}
		return &nc
	}
	return nil
}

// pick maps a reported option index back to the stored value. A group that
// could not be built reports -1, and that must keep the old value rather than
// select the first alternative.
func pick(reported string, options []Option) (string, bool) {
	i, err := strconv.Atoi(reported)
	if err != nil || i < 0 || i >= len(options) {
		return "", false
	}
	return options[i].Value, true
}

func assign(cfg *config.Config, key Key, value string) {
	switch key {
	case KeyUnits:
		cfg.Units = value
	case KeyPressure:
		cfg.PressureUnit = value
	case KeyWind:
		cfg.WindUnit = value
	case KeyTheme:
		cfg.IconTheme = value
	case KeyLanguage:
		cfg.Language = value
	case KeyInterval:
		if m, err := strconv.Atoi(value); err == nil {
			cfg.UpdateInterval = m
		}
	}
}
