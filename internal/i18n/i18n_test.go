package i18n

import (
	"testing"
)

func TestI18nNonEmptyStrings(t *testing.T) {
	langs := []Lang{EN, UK}
	for _, l := range langs {
		if l.Settings() == "" {
			t.Errorf("Settings() is empty for lang %s", l)
		}
		if l.Celsius() == "" {
			t.Errorf("Celsius() is empty for lang %s", l)
		}
		if l.Fahrenheit() == "" {
			t.Errorf("Fahrenheit() is empty for lang %s", l)
		}
		if l.MmHg() == "" {
			t.Errorf("MmHg() is empty for lang %s", l)
		}
		if l.HPa() == "" {
			t.Errorf("HPa() is empty for lang %s", l)
		}
		if l.InHg() == "" {
			t.Errorf("InHg() is empty for lang %s", l)
		}
		if l.PrecipUnit() == "" {
			t.Errorf("PrecipUnit() is empty for lang %s", l)
		}
		if l.ThemeGroup() == "" {
			t.Errorf("ThemeGroup() is empty for lang %s", l)
		}
		if l.LanguageGroup() == "" {
			t.Errorf("LanguageGroup() is empty for lang %s", l)
		}
		if l.TemperatureGroup() == "" {
			t.Errorf("TemperatureGroup() is empty for lang %s", l)
		}
		if l.PressureGroup() == "" {
			t.Errorf("PressureGroup() is empty for lang %s", l)
		}
		if l.WindGroup() == "" {
			t.Errorf("WindGroup() is empty for lang %s", l)
		}
		if l.FontScaleGroup() == "" {
			t.Errorf("FontScaleGroup() is empty for lang %s", l)
		}
		if l.ThemeAuto() == "" {
			t.Errorf("ThemeAuto() is empty for lang %s", l)
		}
		if l.ThemeDark() == "" {
			t.Errorf("ThemeDark() is empty for lang %s", l)
		}
		if l.ThemeLight() == "" {
			t.Errorf("ThemeLight() is empty for lang %s", l)
		}
		if l.NetworkError() == "" {
			t.Errorf("NetworkError() is empty for lang %s", l)
		}
		if l.ForecastTitle() == "" {
			t.Errorf("ForecastTitle() is empty for lang %s", l)
		}
		if l.CloseLabel() == "" {
			t.Errorf("CloseLabel() is empty for lang %s", l)
		}
		if l.SaveBtn() == "" {
			t.Errorf("SaveBtn() is empty for lang %s", l)
		}
		if l.CancelBtn() == "" {
			t.Errorf("CancelBtn() is empty for lang %s", l)
		}
	}
}

func TestConditions(t *testing.T) {
	codes := []int{0, 1, 3, 45, 51, 61, 71, 80, 85, 95, 999}
	for _, code := range codes {
		if EN.Condition(code) == "" {
			t.Errorf("Condition(%d) is empty for EN", code)
		}
		if UK.Condition(code) == "" {
			t.Errorf("Condition(%d) is empty for UK", code)
		}
	}
}

func TestParseLang(t *testing.T) {
	if ParseLang("uk") != UK {
		t.Errorf("ParseLang(\"uk\") = %s, want uk", ParseLang("uk"))
	}
	if ParseLang("en") != EN {
		t.Errorf("ParseLang(\"en\") = %s, want en", ParseLang("en"))
	}
	if ParseLang("ru") != EN {
		t.Errorf("ParseLang(\"ru\") = %s, want en (default)", ParseLang("ru"))
	}
}
