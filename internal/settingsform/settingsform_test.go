package settingsform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Peritius/Nimbus/internal/config"
	"github.com/Peritius/Nimbus/internal/i18n"
)

// tempConfig points config.Save and config.Delete at a throwaway directory.
// Both Windows (%AppData%) and the XDG platforms are covered, because this test
// runs on every one of them.
func tempConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
}

func TestBuildCoversEveryKey(t *testing.T) {
	fields := Build(config.Default(), i18n.EN)
	want := []Key{
		KeyCity, KeyResults, KeyLat, KeyLon,
		KeyUnits, KeyPressure, KeyWind, KeyTheme, KeyLanguage,
		KeyFontScale, KeyInterval,
	}
	if len(fields) != len(want) {
		t.Fatalf("Build returned %d fields, want %d", len(fields), len(want))
	}
	for i, f := range fields {
		if f.Key != want[i] {
			t.Errorf("field %d has key %d, want %d", i, f.Key, want[i])
		}
	}
}

func TestDefaultIntervalIsOffered(t *testing.T) {
	// The default used to be ten minutes, which no dropdown offered: the first
	// Save silently rewrote it to five. It is now the first option, so opening
	// the form and saving it unchanged is a no-op.
	cfg := config.Default()
	if got := IntervalIndex(cfg.UpdateInterval); got != 0 {
		t.Errorf("IntervalIndex(default) = %d, want the first option", got)
	}
	if Intervals[0] != cfg.UpdateInterval {
		t.Errorf("the first interval is %d, default is %d", Intervals[0], cfg.UpdateInterval)
	}
}

func TestIntervalIndexUnknownValue(t *testing.T) {
	// A hand-edited file can still hold a value the dropdown does not offer.
	// The form has to show something, and the first option is the answer the
	// other backends have always given.
	if got := IntervalIndex(10); got != 0 {
		t.Errorf("IntervalIndex(10) = %d, want the first option", got)
	}
}

func TestIntervalLabelsAreLocalised(t *testing.T) {
	if i18n.EN.IntervalLabel(60) == i18n.UK.IntervalLabel(60) {
		t.Error("the hour caption is the same in both languages")
	}
	for _, m := range Intervals {
		if i18n.EN.IntervalLabel(m) == "" || i18n.UK.IntervalLabel(m) == "" {
			t.Errorf("interval %d has an empty caption", m)
		}
	}
}

func TestAdoptSave(t *testing.T) {
	tempConfig(t)
	cfg := config.Default()

	values := map[Key]string{
		KeyCity:      "Lviv",
		KeyLat:       "49.8397",
		KeyLon:       "24.0297",
		KeyUnits:     "1", // fahrenheit
		KeyPressure:  "2", // inhg
		KeyWind:      "1", // kmh
		KeyTheme:     "1", // dark
		KeyLanguage:  "1", // uk
		KeyFontScale: "80",
		KeyInterval:  "2", // one hour
	}
	nc := Adopt(cfg, values, ActionSave)
	if nc == nil {
		t.Fatal("Adopt returned nil for a save")
	}
	for _, c := range []struct {
		name string
		got  any
		want any
	}{
		{"city", nc.CityName, "Lviv"},
		{"latitude", nc.Latitude, 49.8397},
		{"longitude", nc.Longitude, 24.0297},
		{"units", nc.Units, "fahrenheit"},
		{"pressure", nc.PressureUnit, "inhg"},
		{"wind", nc.WindUnit, "kmh"},
		{"theme", nc.IconTheme, "dark"},
		{"language", nc.Language, "uk"},
		{"font scale", nc.FontScale, 80},
		{"interval", nc.UpdateInterval, 60},
	} {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if _, err := os.Stat(filepath.Join(mustConfigDir(t), "Nimbus", "config.json")); err != nil {
		t.Errorf("the configuration was not written: %v", err)
	}
}

func TestAdoptMissingKeysKeepValues(t *testing.T) {
	tempConfig(t)
	cfg := config.Default()
	cfg.Units = "fahrenheit"
	cfg.IconTheme = "light"

	// A renderer that could not show the theme switch reports no theme, and a
	// hidden field must not overwrite a preference set elsewhere.
	nc := Adopt(cfg, map[Key]string{KeyCity: "Odesa"}, ActionSave)
	if nc == nil {
		t.Fatal("Adopt returned nil for a save")
	}
	if nc.Units != "fahrenheit" {
		t.Errorf("units = %q, want the old value", nc.Units)
	}
	if nc.IconTheme != "light" {
		t.Errorf("theme = %q, want the old value", nc.IconTheme)
	}
	if nc.CityName != "Odesa" {
		t.Errorf("city = %q, want Odesa", nc.CityName)
	}
}

func TestAdoptOutOfRangeKeepsValues(t *testing.T) {
	tempConfig(t)
	cfg := config.Default()
	cfg.Units = "fahrenheit"

	// -1 is what a group that could not be built reports. config.Pick would
	// turn it into the first option, which is exactly the overwrite this
	// guards against.
	nc := Adopt(cfg, map[Key]string{KeyUnits: "-1", KeyWind: "99"}, ActionSave)
	if nc == nil {
		t.Fatal("Adopt returned nil for a save")
	}
	if nc.Units != "fahrenheit" {
		t.Errorf("units = %q, want the old value", nc.Units)
	}
	if nc.WindUnit != "ms" {
		t.Errorf("wind = %q, want the old value", nc.WindUnit)
	}
}

func TestAdoptCancelChangesNothing(t *testing.T) {
	tempConfig(t)
	if nc := Adopt(config.Default(), map[Key]string{KeyCity: "Lviv"}, ActionCancel); nc != nil {
		t.Errorf("Adopt returned %+v for a cancel", nc)
	}
}

func TestAdoptResetDeletesAndReturnsDefaults(t *testing.T) {
	tempConfig(t)
	cfg := config.Default()
	cfg.CityName = "Lviv"
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	nc := Adopt(cfg, nil, ActionReset)
	if nc == nil {
		t.Fatal("Adopt returned nil for a reset")
	}
	if nc.CityName != config.Default().CityName {
		t.Errorf("reset kept city %q", nc.CityName)
	}
	if _, err := os.Stat(filepath.Join(mustConfigDir(t), "Nimbus", "config.json")); !os.IsNotExist(err) {
		t.Errorf("the configuration file still exists: %v", err)
	}
}

func mustConfigDir(t *testing.T) string {
	t.Helper()
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
