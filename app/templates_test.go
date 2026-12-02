package main

import (
	"strings"
	"testing"
)

func TestDetailTemplateRenders(t *testing.T) {
	SetLang(LangEN)

	var b strings.Builder
	data := DetailData{
		Info:        cacheItem{Region: "Mystery Lake"},
		ID:          "2026-01-01-00-00-00",
		Afflictions: afflictionList(GlobalData{ActiveAffliction: map[string]bool{}}),
	}
	if err := detailTmpl.Execute(&b, data); err != nil {
		t.Fatal(err)
	}

	out := b.String()
	for _, want := range []string{
		"Mystery Lake", "lang-switch", "/set-lang?lang=ru", "/set-lang?lang=en",
		// edit UI
		"showEditModal", "/edit/2026-01-01-00-00-00", "edit-modal", "EDIT",
		"data-field=\"condition\"", "data-field=\"calories\"", "data-affliction=\"blood_loss\"", "edit-initial", "SAVE EDITOR",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered page missing %q", want)
		}
	}
}

func TestWeatherLabelsTranslated(t *testing.T) {
	SetLang(LangRU)
	t.Cleanup(func() { SetLang(LangEN) })

	var b strings.Builder
	data := DetailData{
		Info:           cacheItem{Region: "Test"},
		ID:             "id",
		Afflictions:    afflictionList(GlobalData{ActiveAffliction: map[string]bool{}}),
		Global:         GlobalData{Weather: "Blizzard", ActiveAffliction: map[string]bool{}},
		WeatherOptions: weatherStages,
	}
	if err := detailTmpl.Execute(&b, data); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, `value="Blizzard" selected`) {
		t.Fatal("Blizzard should be selected")
	}
	if !strings.Contains(out, "Метель") {
		t.Fatal("Russian weather label missing")
	}
	if strings.Contains(out, ">Blizzard<") {
		t.Fatal("weather label should be translated, not the raw stage name")
	}
}
