package main

import (
	"html/template"
	"log"
	"math"
	"net/http"
	"strings"
)

const langSwitchSrc = `<div class="lang-switch">
        <a class="lang-link{{if eq Lang "ru"}} active{{end}}" href="/set-lang?lang=ru" onclick="localStorage.setItem('lang','ru')">RU</a>
        <span class="lang-sep">/</span>
        <a class="lang-link{{if eq Lang "en"}} active{{end}}" href="/set-lang?lang=en" onclick="localStorage.setItem('lang','en')">EN</a>
      </div>`

// editNumberSrc renders a numeric field with a number input and a synced
// range slider. It is used inside the save editor.
const editNumberSrc = `{{define "edit-number"}}<div class="edit-row">
  <label>{{.Label}}{{if .Unit}}<span class="edit-unit">{{.Unit}}</span>{{end}}</label>
  {{if .Hint}}<span class="edit-hint">{{.Hint}}</span>{{end}}
  {{if .Ranged}}
  <div class="edit-slider">
    <input type="number" class="modal-input" data-field="{{.Field}}" data-min="{{if .Min}}{{.Min}}{{else}}0{{end}}" data-max="{{.Max}}" step="{{.Step}}" value="{{.Value}}" oninput="syncRange(this)">
    <input type="range" class="modal-range" min="{{if .Min}}{{.Min}}{{else}}0{{end}}" max="{{.Max}}" step="{{.Step}}" value="{{.Value}}" oninput="syncNumber(this)">
  </div>
  {{else}}
  <div class="edit-slider">
    <input type="number" class="modal-input" data-field="{{.Field}}" data-min="1" step="{{.Step}}" value="{{.Value}}">
  </div>
  {{end}}
</div>{{end}}`

// newPageTemplate builds a page template with the shared language switcher
// available as {{template "lang_switch" .}}.
func newPageTemplate(name, body string) *template.Template {
	t := template.New("lang_switch").Funcs(template.FuncMap{
		"T":     T,
		"Lang":  func() string { return string(GetLang()) },
		"lower": strings.ToLower,
		// num2 / num0 render numbers for inputs and inline JSON: trim to two
		// (or zero) decimals and keep float64 so values stay numeric.
		"num2": func(v float64) float64 { return math.Round(v*100) / 100 },
		"num0": func(v float64) float64 { return math.Round(v) },
		// limMin / limMax / limStep expose the per-field editor ranges.
		"limMin":  func(field string) float64 { return editLimitFor(field).Min },
		"limMax":  func(field string) float64 { return editLimitFor(field).Max },
		"limStep": func(field string) float64 { return editLimitFor(field).Step },
		// dict builds a map for parameterised sub-templates.
		"dict": func(kv ...interface{}) map[string]interface{} {
			m := make(map[string]interface{}, len(kv)/2)
			for i := 0; i+1 < len(kv); i += 2 {
				k, _ := kv[i].(string)
				m[k] = kv[i+1]
			}
			return m
		},
	})
	template.Must(t.Parse(langSwitchSrc))
	template.Must(t.Parse(editNumberSrc))
	template.Must(t.New(name).Parse(body))
	return t.Lookup(name)
}

// renderHTML writes an HTML page with the caching policy required by the UI.
func renderHTML(w http.ResponseWriter, tmpl *template.Template, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	if err := tmpl.Execute(w, data); err != nil {
		log.Println("Template error:", err)
	}
}
