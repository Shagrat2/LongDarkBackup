package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	lzf "github.com/zhuyie/golzf"
)

// ── Save editing ──

// Affliction represents one editable affliction in the save editor.
type Affliction struct {
	Key    string
	Label  string
	Active bool
}

// afflictionDefs defines every supported affliction: its m_Dict["global"] key
// and the i18n message used as its label.
var afflictionDefs = []struct{ Key, Msg string }{
	{"blood_loss", MsgBloodLoss},
	{"broken_ribs", MsgBrokenRibs},
	{"burns", MsgBurns},
	{"electric_burns", MsgElectricBurns},
	{"frostbite", MsgFrostbite},
	{"sprained_ankle", MsgSprainedAnkle},
	{"sprained_wrist", MsgSprainedWrist},
	{"sprain_pain", MsgSprainPain},
	{"food_poisoning", MsgFoodPoisoning},
	{"dysentery", MsgDysentery},
	{"infection_risk", MsgInfectionRisk},
	{"infection", MsgInfection},
	{"hypothermia", MsgHypothermia},
	{"intestinal_parasites", MsgIntestinalPar},
	{"scurvy", MsgScurvy},
	{"headache", MsgHeadache},
	{"insomnia", MsgInsomnia},
	{"severe_laceration", MsgSevereLac},
	{"suffocating", MsgSuffocating},
}

// SaveEdit describes what the user changed in the editor. Nil fields are left
// untouched; Afflictions maps an affliction key to the requested state.
type SaveEdit struct {
	Condition   *float64        `json:"condition,omitempty"`
	Calories    *float64        `json:"calories,omitempty"`
	Thirst      *float64        `json:"thirst,omitempty"`
	Fatigue     *float64        `json:"fatigue,omitempty"`
	Freezing    *float64        `json:"freezing,omitempty"`
	Afflictions map[string]bool `json:"afflictions,omitempty"`

	// Inventory: remove entries by current index and/or add new prefabs.
	// AddAmounts overrides AddUnits per added entry, positionally matching
	// AddItems (pieces or liters).
	RemoveItems []int     `json:"remove_items,omitempty"`
	AddItems    []string  `json:"add_items,omitempty"`
	AddUnits    *float64  `json:"add_units,omitempty"`
	AddAmounts  []float64 `json:"add_amounts,omitempty"`

	// SetVolume writes a volume in liters for inventory entry index -> value.
	// Used to repair containers whose stored volume is garbage.
	SetVolume map[string]float64 `json:"set_volume,omitempty"`

	// RepairItems raises durability to max; DryItems clears clothing wetness.
	// Items that cannot do it are skipped.
	RepairItems []int `json:"repair_items,omitempty"`
	DryItems    []int `json:"dry_items,omitempty"`

	// WellFed toggles the Well Fed bonus (m_WellFedSerialized).
	WellFed *bool `json:"well_fed,omitempty"`

	// Timed buffs in m_PlayerManagerSerialized (hours remaining).
	Warming *float64 `json:"warming,omitempty"`
	Coffee  *float64 `json:"coffee,omitempty"`
	Rest    *float64 `json:"rest,omitempty"`

	// Weather sets the current weather stage (Clear, Blizzard, ...).
	Weather *string `json:"weather,omitempty"`

	// Time editing: the in-game day number and the hour of that day.
	Day  *int     `json:"day,omitempty"`
	Hour *float64 `json:"hour,omitempty"`
}

// Empty reports whether the edit changes nothing.
func (e SaveEdit) Empty() bool {
	if e.Condition != nil || e.Calories != nil || e.Thirst != nil || e.Fatigue != nil || e.Freezing != nil {
		return false
	}
	if len(e.Afflictions) > 0 || len(e.RemoveItems) > 0 || len(e.AddItems) > 0 || len(e.SetVolume) > 0 || len(e.RepairItems) > 0 || len(e.DryItems) > 0 {
		return false
	}
	if e.Day != nil || e.Hour != nil || e.WellFed != nil || e.Warming != nil || e.Coffee != nil || e.Rest != nil || e.Weather != nil {
		return false
	}
	return true
}

// Game-rule constants for buffs and the Well Fed bonus.
const (
	wellFedThresholdHours = 72.0  // hours without starving to grant Well Fed
	wellFedEnableHours    = 100.0 // value written when enabling Well Fed
	warmingBuffDuration   = 1.0   // hot drink/food warmth
	coffeeBuffDuration    = 1.0   // coffee fatigue buff
	restBuffDuration      = 6.0   // rest condition recovery
	buffRateScale         = 0.5   // rate multiplier while a buff is active
)

// editLimit is the allowed range for one editable numeric field.
type editLimit struct {
	Min  float64
	Max  float64
	Step float64
}

// editLimits holds the hard server-side validation bounds for the editor's
// numeric fields. The form uses these for most fields, but the condition and
// calorie sliders are additionally capped per save (ConditionMax/CalorieMax);
// those caps are advisory for the UI while these bounds remain the API limit.
var editLimits = map[string]editLimit{
	"condition": {0, 100, 0.01}, // percent
	"calories":  {0, 2500, 10},  // kcal reserve
	"thirst":    {0, 100, 0.01}, // percent
	"fatigue":   {0, 100, 0.01}, // percent
	"freezing":  {0, 100, 0.01}, // percent
	"warming":   {0, warmingBuffDuration, 0.1},
	"coffee":    {0, coffeeBuffDuration, 0.1},
	"rest":      {0, restBuffDuration, 0.1},
}

func editLimitFor(field string) editLimit {
	if l, ok := editLimits[field]; ok {
		return l
	}
	return editLimit{0, 100, 1}
}

// validate checks numeric ranges.
func (e SaveEdit) validate() error {
	for _, f := range []struct {
		name string
		v    *float64
	}{
		{"condition", e.Condition},
		{"thirst", e.Thirst},
		{"fatigue", e.Fatigue},
		{"freezing", e.Freezing},
		{"calories", e.Calories},
		{"warming", e.Warming},
		{"coffee", e.Coffee},
		{"rest", e.Rest},
	} {
		if f.v == nil {
			continue
		}
		lim := editLimitFor(f.name)
		if *f.v < lim.Min || *f.v > lim.Max {
			return fmt.Errorf(T(MsgRangeErr), lim.Min, lim.Max)
		}
	}
	if e.Weather != nil && !validWeatherStage(*e.Weather) {
		return fmt.Errorf(T(MsgEditBadRequest))
	}
	for k := range e.Afflictions {
		if !isKnownAffliction(k) {
			return fmt.Errorf(T(MsgUnknownAffl), k)
		}
	}
	if e.AddUnits != nil && (*e.AddUnits < 0 || *e.AddUnits > 100000) {
		return fmt.Errorf(T(MsgRangeErr), 0, 100000)
	}
	for _, v := range e.AddAmounts {
		if v < 0 || v > 100000 {
			return fmt.Errorf(T(MsgRangeErr), 0, 100000)
		}
	}
	for _, v := range e.SetVolume {
		if v < 0 || v > 100 {
			return fmt.Errorf(T(MsgRangeErr), 0, 100)
		}
	}
	if e.Day != nil && (*e.Day < 1 || *e.Day > 100000) {
		return fmt.Errorf(T(MsgRangeErr), 1, 100000)
	}
	if e.Hour != nil && (*e.Hour < 0 || *e.Hour >= 24) {
		return fmt.Errorf(T(MsgHourRange))
	}
	for _, PREFAB := range e.AddItems {
		if _, ok := catalogByPrefab[PREFAB]; !ok {
			return fmt.Errorf(T(MsgUnknownItem), PREFAB)
		}
	}
	for _, i := range e.RemoveItems {
		if i < 0 {
			return fmt.Errorf(T(MsgEditBadRequest))
		}
	}
	return nil
}

func isKnownAffliction(key string) bool {
	for _, d := range afflictionDefs {
		if d.Key == key {
			return true
		}
	}
	return false
}

// lenientReplacer rewrites Unity's non-JSON number tokens so fastjson-style
// saves can be parsed. It is built once and reused on every call.
var lenientReplacer = strings.NewReplacer(
	":-Infinity", ":-1e38",
	",-Infinity", ",-1e38",
	"[-Infinity", "[-1e38",
	":Infinity", ":1e38",
	",Infinity", ",1e38",
	"[Infinity", "[1e38",
	":NaN", ":0",
	",NaN", ",0",
	"[NaN", "[0",
)

// parseLenientMap parses a small JSON object the way Unity writes it:
// Infinity, -Infinity and NaN tokens are not valid JSON. They are replaced
// only at value positions (after ':', ',' or '['), so the replacement never
// corrupts string values such as embedded base64 data.
func parseLenientMap(s string) map[string]interface{} {
	if s == "" {
		return nil
	}
	cleaned := lenientReplacer.Replace(s)
	var m map[string]interface{}
	if json.Unmarshal([]byte(cleaned), &m) != nil {
		return nil
	}
	return m
}

// restoreUnityTokens converts the finite stand-ins used by parseLenientMap
// back to the Infinity tokens Unity itself writes to save files. The token can
// appear after ':', ',' or '[' (object value, array element, array start).
func restoreUnityTokens(s string) string {
	for _, p := range []string{":", ",", "["} {
		s = strings.ReplaceAll(s, p+"-1e+38", p+"-Infinity")
		s = strings.ReplaceAll(s, p+"1e+38", p+"Infinity")
	}
	return s
}

// withDictEntry applies fn to the dict stored under key in the global map.
// Both serialized (JSON string) and deserialized (map) values are supported.
// A missing or unparseable entry is reported as an error so a requested edit
// is never silently dropped.
func withDictEntry(g map[string]interface{}, key string, fn func(m map[string]interface{})) error {
	switch v := g[key].(type) {
	case string:
		m := parseLenientMap(v)
		if m == nil {
			return fmt.Errorf("%s: %s", T(MsgEditApplyFailed), key)
		}
		fn(m)
		b, err := json.Marshal(m)
		if err != nil {
			return fmt.Errorf("%s: %s", T(MsgEditApplyFailed), key)
		}
		g[key] = string(b)
		return nil
	case map[string]interface{}:
		fn(v)
		return nil
	default:
		return fmt.Errorf("%s: %s", T(MsgEditApplyFailed), key)
	}
}

// hasAnyArray reports whether at least one of the arrays is non-empty.
func hasAnyArray(m map[string]interface{}, keys ...string) bool {
	for _, k := range keys {
		if arr, ok := m[k].([]interface{}); ok && len(arr) > 0 {
			return true
		}
	}
	return false
}

// serializeEntry encodes a map back into a nested JSON string.
func serializeEntry(m map[string]interface{}) (string, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// afflictionActive reports whether an affliction key is currently active in
// the global dict.
func afflictionActive(g map[string]interface{}, key string) bool {
	m := func(k string) map[string]interface{} {
		switch v := g[k].(type) {
		case string:
			return parseLenientMap(v)
		case map[string]interface{}:
			return v
		}
		return nil
	}
	nonEmpty := func(k string) bool {
		s, _ := g[k].(string)
		return s != "" && s != "{}" && s != "[]"
	}

	switch key {
	case "blood_loss":
		return hasAnyArray(m("m_BloodLossSerialized"), "m_Locations")
	case "broken_ribs":
		return hasAnyArray(m("m_BrokenRibSerialized"), "m_Locations")
	case "infection":
		return hasAnyArray(m("m_InfectionSerialized"), "m_Locations")
	case "infection_risk":
		return hasAnyArray(m("m_InfectionRiskSerialized"), "m_Locations")
	case "sprained_ankle":
		return hasAnyArray(m("m_SprainedAnkleSerialized"), "m_Locations")
	case "sprained_wrist":
		return hasAnyArray(m("m_SprainedWristSerialized"), "m_Locations")
	case "sprain_pain":
		return hasAnyArray(m("m_SprainPainSerialized"), "m_Locations")
	case "frostbite":
		return hasAnyArray(m("m_FrostbiteSerialized"), "m_LocationsWithActiveFrostbite")
	case "headache":
		return hasAnyArray(m("m_HeadacheSerialized"), "m_ListOfParamData")
	case "insomnia":
		return hasAnyArray(m("m_InsomniaSerialized"), "m_ListOfParamData")
	case "burns":
		return nonEmpty("m_BurnsSerialized")
	case "electric_burns":
		return nonEmpty("m_BurnsElectricSerialized")
	case "suffocating":
		return nonEmpty("m_SuffocatingSerialized")
	case "food_poisoning":
		v, _ := m("m_FoodPoisoningSerialized")["m_CauseLocID"].(string)
		return v != ""
	case "dysentery":
		_, ok := m("m_DysenterySerialized")["m_DurationHours"]
		return ok
	case "hypothermia":
		mm := m("m_HypothermiaSerialized")
		if active, _ := mm["m_Active"].(bool); active {
			return true
		}
		v, _ := mm["m_ElapsedHours"].(float64)
		return v > 0
	case "intestinal_parasites":
		v, _ := m("m_IntestinalParasitesSerialized")["m_HasParasites"].(bool)
		return v
	case "scurvy":
		mm := m("m_ScurvySerialized")
		enabled, _ := mm["m_Enabled"].(bool)
		repaired, _ := mm["m_Repaired"].(bool)
		return enabled && !repaired
	case "severe_laceration":
		mm := m("m_SevereLacerationSerialized")
		v, _ := mm["m_IsActive"].(bool)
		return v
	}
	return false
}

// afflictionDefaults holds canonical inactive structures used when a save
// does not contain the corresponding entry yet.
var afflictionDefaults = map[string]string{
	"m_BloodLossSerialized":           `{"m_CausesLocIDs":[],"m_Locations":[],"m_ElapsedHoursList":[],"m_DurationHoursList":[]}`,
	"m_BrokenRibSerialized":           `{"m_CausesLocIDs":[],"m_Locations":[],"m_PainKillersTaken":[],"m_BandagesApplied":[],"m_ElapsedRestList":[],"m_NumHoursRestForCureList":[]}`,
	"m_InfectionSerialized":           `{"m_CausesLocIDs":[],"m_Locations":[],"m_ElapsedHoursList":[],"m_DurationHoursList":[],"m_AntibioticsTakenList":[],"m_ElapsedRestList":[]}`,
	"m_InfectionRiskSerialized":       `{"m_CausesLocIDs":[],"m_Locations":[],"m_ElapsedHoursList":[],"m_DurationHoursList":[],"m_AntisepticTakenList":[],"m_CurrentInfectionChanceList":[],"m_ConstantAfflictionIndices":[]}`,
	"m_SprainedAnkleSerialized":       `{"m_CausesLocIDs":[],"m_Locations":[],"m_ElapsedHoursList":[],"m_DurationHoursList":[],"m_ElapsedRestList":[]}`,
	"m_SprainedWristSerialized":       `{"m_CausesLocIDs":[],"m_Locations":[],"m_ElapsedHoursList":[],"m_DurationHoursList":[],"m_ElapsedRestList":[]}`,
	"m_SprainPainSerialized":          `{"m_Locations":[],"m_Causes":[],"m_EndTimes":[]}`,
	"m_FrostbiteSerialized":           `{"m_LocationsWithActiveFrostbite":[],"m_LocationsWithFrostbiteRisk":[],"m_LocationsCurrentFrostbiteDamage":[]}`,
	"m_FoodPoisoningSerialized":       `{"m_CauseLocID":""}`,
	"m_DysenterySerialized":           `{"m_CleanWaterConsumedLiters":0.0}`,
	"m_HypothermiaSerialized":         `{"m_ElapsedHours":0.0}`,
	"m_IntestinalParasitesSerialized": `{}`,
	"m_HeadacheSerialized":            `{"m_IsUpdatedProxyVersion":true,"m_ListOfParamData":[]}`,
	"m_InsomniaSerialized":            `{"m_ListOfParamData":[],"m_ResistInsomniaBuffMultiplier":1.0}`,
}

// setAffliction activates or clears one affliction. Exact structures match
// the variants found in real saves.
func setAffliction(g map[string]interface{}, key string, on bool) {
	// Helper to fetch a mutable entry (always serialized as a string).
	entry := func(k string) (map[string]interface{}, bool) {
		m := parseLenientMap(func() string { s, _ := g[k].(string); return s }())
		if m == nil {
			return nil, false
		}
		return m, true
	}
	commit := func(k string, m map[string]interface{}) {
		if s, err := serializeEntry(m); err == nil {
			g[k] = s
		}
	}

	// defaultEntry returns the entry, creating the canonical inactive
	// structure when the save has no value for this key yet.
	defaultEntry := func(k string) (map[string]interface{}, bool) {
		if m, ok := entry(k); ok {
			return m, true
		}
		if def, ok := afflictionDefaults[k]; ok {
			return parseLenientMap(def), true
		}
		return nil, false
	}

	// listAffliction builds / clears vector-based afflictions.
	listAffliction := func(k, cause string, base, duration float64) {
		m, ok := defaultEntry(k)
		if !ok {
			return
		}
		if !on {
			for _, f := range []string{"m_CausesLocIDs", "m_Locations", "m_ElapsedHoursList", "m_DurationHoursList"} {
				if _, has := m[f]; has {
					m[f] = []interface{}{}
				}
			}
			if _, has := m["m_ConstantAfflictionIndices"]; has {
				m["m_ConstantAfflictionIndices"] = []interface{}{}
			}
			commit(k, m)
			return
		}
		m["m_CausesLocIDs"] = []interface{}{cause}
		m["m_Locations"] = []interface{}{float64(0)}
		m["m_ElapsedHoursList"] = []interface{}{base}
		m["m_DurationHoursList"] = []interface{}{duration}
		commit(k, m)
	}

	switch key {
	case "blood_loss":
		listAffliction("m_BloodLossSerialized", "GAMEPLAY_WolfBite", 0, 15000)
	case "broken_ribs":
		if m, ok := defaultEntry("m_BrokenRibSerialized"); ok {
			if on {
				m["m_CausesLocIDs"] = []interface{}{"GAMEPLAY_MooseStompAttack"}
				m["m_Locations"] = []interface{}{float64(6)}
				m["m_PainKillersTaken"] = []interface{}{float64(0)}
				m["m_BandagesApplied"] = []interface{}{float64(0)}
				m["m_ElapsedRestList"] = []interface{}{float64(0)}
				m["m_NumHoursRestForCureList"] = []interface{}{float64(120)}
			} else {
				for _, f := range []string{"m_CausesLocIDs", "m_Locations", "m_PainKillersTaken", "m_BandagesApplied", "m_ElapsedRestList", "m_NumHoursRestForCureList"} {
					if _, has := m[f]; has {
						m[f] = []interface{}{}
					}
				}
			}
			commit("m_BrokenRibSerialized", m)
		}
	case "infection":
		listAffliction("m_InfectionSerialized", "GAMEPLAY_WolfBite", 0, 24)
	case "infection_risk":
		listAffliction("m_InfectionRiskSerialized", "GAMEPLAY_WolfBite", 0, 20)
		if m, ok := defaultEntry("m_InfectionRiskSerialized"); ok {
			if on {
				m["m_CurrentInfectionChanceList"] = []interface{}{float64(50)}
			}
			commit("m_InfectionRiskSerialized", m)
		}
	case "sprained_ankle":
		listAffliction("m_SprainedAnkleSerialized", "GAMEPLAY_Fall", 0, 60)
	case "sprained_wrist":
		listAffliction("m_SprainedWristSerialized", "GAMEPLAY_Fall", 0, 60)
	case "sprain_pain":
		if m, ok := defaultEntry("m_SprainPainSerialized"); ok {
			if on {
				m["m_Locations"] = []interface{}{float64(3)}
				m["m_Causes"] = []interface{}{"GAMEPLAY_Fall"}
				m["m_EndTimes"] = []interface{}{float64(90)}
			} else {
				for _, f := range []string{"m_Locations", "m_Causes", "m_EndTimes"} {
					if _, has := m[f]; has {
						m[f] = []interface{}{}
					}
				}
				delete(m, "m_SecondsSinceLastPulseFx")
			}
			commit("m_SprainPainSerialized", m)
		}
	case "burns":
		if s, _ := g["m_BurnsSerialized"].(string); s == "" || s == "{}" {
			if on {
				g["m_BurnsSerialized"] = `{"m_ElapsedHours":0.0,"m_DurationHours":24.0,"m_PainKillersTaken":false,"m_BandageApplied":false,"m_NumBurnRemindersPlayed":0,"m_SecondsUntilNextBurnReminder":0.0,"m_CauseLocID":"GAMEPLAY_Campfire"}`
			}
		} else if !on {
			g["m_BurnsSerialized"] = "{}"
		}
	case "electric_burns":
		if s, _ := g["m_BurnsElectricSerialized"].(string); s == "" || s == "{}" {
			if on {
				g["m_BurnsElectricSerialized"] = `{"m_Active":false,"m_ElapsedHours":0.0,"m_DurationHours":12.0,"m_PainKillersTaken":false,"m_BandageApplied":false,"m_NumBurnRemindersPlayed":0,"m_SecondsUntilNextBurnReminder":0.0}`
			}
		} else if !on {
			g["m_BurnsElectricSerialized"] = "{}"
		}
	case "suffocating":
		if s, _ := g["m_SuffocatingSerialized"].(string); s == "" || s == "{}" {
			if on {
				g["m_SuffocatingSerialized"] = `{"m_TimeRemaining":50.0}`
			}
		} else if !on {
			g["m_SuffocatingSerialized"] = "{}"
		}
	case "frostbite":
		if m, ok := defaultEntry("m_FrostbiteSerialized"); ok {
			if on {
				m["m_LocationsWithActiveFrostbite"] = []interface{}{float64(3)}
			} else if _, has := m["m_LocationsWithActiveFrostbite"]; has {
				m["m_LocationsWithActiveFrostbite"] = []interface{}{}
			}
			commit("m_FrostbiteSerialized", m)
		}
	case "food_poisoning":
		if m, ok := defaultEntry("m_FoodPoisoningSerialized"); ok {
			if on {
				m["m_CauseLocID"] = "GAMEPLAY_TaintedFood"
				m["m_ElapsedHours"] = float64(0)
				m["m_DurationHours"] = float64(18)
				m["m_AntibioticsTaken"] = false
				m["m_ElapsedRest"] = float64(0)
			} else {
				if _, has := m["m_CauseLocID"]; has {
					m["m_CauseLocID"] = ""
				}
			}
			commit("m_FoodPoisoningSerialized", m)
		}
	case "dysentery":
		if m, ok := defaultEntry("m_DysenterySerialized"); ok {
			if on {
				m["m_DurationHours"] = float64(24)
				m["m_ElapsedHours"] = float64(0)
				m["m_AntibioticsTaken"] = false
				m["m_ElapsedRest"] = float64(0)
			} else {
				delete(m, "m_DurationHours")
			}
			commit("m_DysenterySerialized", m)
		}
	case "hypothermia":
		if m, ok := defaultEntry("m_HypothermiaSerialized"); ok {
			if on {
				m["m_ElapsedHours"] = float64(0.5)
				m["m_Active"] = true
				delete(m, "m_ElapsedWarmTime")
			} else {
				if _, has := m["m_ElapsedHours"]; has {
					m["m_ElapsedHours"] = float64(0)
				}
				if _, has := m["m_Active"]; has {
					m["m_Active"] = false
				}
			}
			commit("m_HypothermiaSerialized", m)
		}
	case "intestinal_parasites":
		if m, ok := defaultEntry("m_IntestinalParasitesSerialized"); ok {
			if on {
				m["m_HasParasites"] = true
			} else {
				delete(m, "m_HasParasites")
			}
			commit("m_IntestinalParasitesSerialized", m)
		}
	case "scurvy":
		if m, ok := g["m_ScurvySerialized"].(map[string]interface{}); ok {
			if on {
				m["m_Enabled"] = true
				m["m_Repaired"] = false
			} else {
				m["m_Repaired"] = true
			}
		}
	case "headache":
		if m, ok := defaultEntry("m_HeadacheSerialized"); ok {
			if on {
				m["m_ListOfParamData"] = []interface{}{map[string]interface{}{"m_LocalizationID": "GAMEPLAY_Headache"}}
			} else if _, has := m["m_ListOfParamData"]; has {
				m["m_ListOfParamData"] = []interface{}{}
			}
			commit("m_HeadacheSerialized", m)
		}
	case "insomnia":
		if m, ok := defaultEntry("m_InsomniaSerialized"); ok {
			if on {
				m["m_ListOfParamData"] = []interface{}{map[string]interface{}{
					"m_InsomniaStatus":               "AfflictionIsHealing",
					"m_InsomniaCausedByLocalizedId":  map[string]interface{}{"m_LocalizationID": "GAMEPLAY_ElectrostaticFog"},
					"m_InsomniaRiskLocalizedId":      map[string]interface{}{"m_LocalizationID": "GAMEPLAY_ESFInsomniaRisk"},
					"m_InsomniaRiskDescription":      map[string]interface{}{"m_LocalizationID": "GAMEPLAY_ESFInsomniaRiskDescription"},
					"m_NumHoursToRestore":            float64(24),
					"m_NumHoursSinceInsomniaStarted": float64(0),
				}}
			} else if _, has := m["m_ListOfParamData"]; has {
				m["m_ListOfParamData"] = []interface{}{}
			}
			commit("m_InsomniaSerialized", m)
		}
	case "severe_laceration":
		if m, ok := g["m_SevereLacerationSerialized"].(map[string]interface{}); ok {
			if on {
				m["m_IsActive"] = true
				m["m_CauseLocID"] = "GAMEPLAY_CougarAttack"
				m["m_TimeWhenActivated"] = float64(0)
				m["m_TimeWhenLastWoundEscalation"] = float64(0)
			} else {
				m["m_IsActive"] = false
				delete(m, "m_CauseLocID")
			}
		}
	}
}

// editSubObject edits a nested object stored as a map or a JSON string. A
// missing entry is created; a present but unparseable entry is an error so an
// edit is never silently applied to a wiped object.
func editSubObject(g map[string]interface{}, key string, fn func(m map[string]interface{})) error {
	if m, ok := g[key].(map[string]interface{}); ok {
		fn(m)
		return nil
	}
	var m map[string]interface{}
	if s, ok := g[key].(string); ok {
		m = parseLenientMap(s)
		if m == nil {
			return fmt.Errorf(T(MsgEditApplyFailed))
		}
	} else {
		m = map[string]interface{}{}
	}
	fn(m)
	b, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf(T(MsgEditApplyFailed))
	}
	g[key] = string(b)
	return nil
}

// applyEdit edits the global dict in place according to e.

func applyEdit(g map[string]interface{}, e SaveEdit) error {
	if e.WellFed != nil {
		if err := editSubObject(g, "m_WellFedSerialized", func(wf map[string]interface{}) {
			if *e.WellFed {
				wf["m_ElapsedHoursNotStarving"] = wellFedEnableHours
			} else {
				wf["m_ElapsedHoursNotStarving"] = 0.0
			}
		}); err != nil {
			return err
		}
	}
	if e.Warming != nil || e.Coffee != nil || e.Rest != nil {
		if err := editSubObject(g, "m_PlayerManagerSerialized", func(pm map[string]interface{}) {
			if e.Warming != nil {
				pm["m_FreezingBuffHoursRemaining"] = *e.Warming
				if *e.Warming > 0 {
					pm["m_FreezingBuffHoursDuration"] = warmingBuffDuration
					pm["m_FreezingRateScale"] = buffRateScale
				}
			}
			if e.Coffee != nil {
				pm["m_FatigueBuffHoursRemaining"] = *e.Coffee
				if *e.Coffee > 0 {
					pm["m_FatigueBuffHoursDuration"] = coffeeBuffDuration
					pm["m_FatigueRateScale"] = buffRateScale
				}
			}
			if e.Rest != nil {
				pm["m_ConditionRestBuffHoursRemaining"] = *e.Rest
				if *e.Rest > 0 {
					pm["m_ConditionRestBuffHoursDuration"] = restBuffDuration
				}
			}
		}); err != nil {
			return err
		}
	}
	if e.Weather != nil {
		stage := *e.Weather
		typ, ok := weatherType(stage)
		if !ok {
			return fmt.Errorf(T(MsgEditBadRequest))
		}
		if err := editSubObject(g, "m_Weather_Serialized", func(w map[string]interface{}) {
			w["m_WeatherStageProxy"] = stage
		}); err != nil {
			return err
		}
		if err := editSubObject(g, "m_WeatherTransition_Serialized", func(t map[string]interface{}) {
			t["m_CurrentWeatherSetName"] = stage
			t["m_CurrentWeatherSetType"] = typ
		}); err != nil {
			return err
		}
	}
	if e.Condition != nil {
		if err := withDictEntry(g, "m_Condition_Serialized", func(m map[string]interface{}) {
			m["m_CurrentHPProxy"] = *e.Condition
		}); err != nil {
			return err
		}
	}

	if e.Calories != nil {
		if err := withDictEntry(g, "m_Hunger_Serialized", func(m map[string]interface{}) {
			m["m_CurrentReserveCaloriesProxy"] = *e.Calories
			if *e.Calories > 0 {
				// A fed save in the game stores only the calorie proxy; the
				// starvation timer/flag fields are absent. Keeping them (even as
				// 0/false) still made the game show the "starving" icon, so drop
				// them to mirror a real fed save.
				delete(m, "m_NumHoursStarving")
				delete(m, "m_StarvingInLog")
				if _, ok := m["m_HungerLevelForPreviousVoiceOver"]; ok {
					m["m_HungerLevelForPreviousVoiceOver"] = "NotHungry"
				}
			}
		}); err != nil {
			return err
		}
	}

	if e.Thirst != nil {
		if err := withDictEntry(g, "m_Thirst_Serialized", func(m map[string]interface{}) {
			m["m_CurrentThirstProxy"] = *e.Thirst
		}); err != nil {
			return err
		}
	}

	if e.Fatigue != nil {
		if err := withDictEntry(g, "m_Fatigue_Serialized", func(m map[string]interface{}) {
			m["m_CurrentFatigueProxy"] = *e.Fatigue
		}); err != nil {
			return err
		}
	}

	if e.Freezing != nil {
		if err := withDictEntry(g, "m_Freezing_Serialized", func(m map[string]interface{}) {
			m["m_CurrentFreezingProxy"] = *e.Freezing
		}); err != nil {
			return err
		}
	}

	for key, on := range e.Afflictions {
		setAffliction(g, key, on)
	}

	if len(e.RemoveItems) > 0 || len(e.AddItems) > 0 || len(e.SetVolume) > 0 || len(e.RepairItems) > 0 || len(e.DryItems) > 0 {
		if err := applyInventoryEdit(g, e); err != nil {
			return err
		}
	}

	if e.Day != nil || e.Hour != nil {
		if err := applyTimeEdit(g, e); err != nil {
			return err
		}
	}

	return nil
}

// applyTimeEdit sets the in-game day and hour, keeping every related counter
// consistent: the day counters, the day-based progress markers and the
// matching day entry in the survival log.
func applyTimeEdit(g map[string]interface{}, e SaveEdit) error {
	tod := deserialize(g, "m_TimeOfDay_Serialized")
	if tod == nil {
		return fmt.Errorf(T(MsgNoTimeData))
	}

	oldDay := int(numOf(tod, "m_UniStormDayNumberProxy"))
	day := oldDay
	if e.Day != nil {
		day = *e.Day
	}
	delta := day - oldDay

	// The game derives the calendar day from the hours survived, not from
	// m_UniStormDayNumberProxy. Move the hours to the target day so the
	// calendar really changes, keeping the time of day.
	var newHours float64 = -1
	if e.Day != nil {
		hours := hoursSurvived(g)
		if hours >= 0 {
			// Offset between the day counter and the hours clock in this save.
			offset := float64(oldDay) - hours/24
			newHours = (float64(day) - offset) * 24
			if newHours < 0 {
				return fmt.Errorf(T(MsgDayTooSmall))
			}
			// Update the shared clock sources; the local tod copy follows below.
			if _, ok := g["m_Weather_Serialized"]; ok {
				if err := withDictEntry(g, "m_Weather_Serialized", func(m map[string]interface{}) {
					if _, ok := m["m_UniStormElapsedHoursProxy"]; ok {
						m["m_UniStormElapsedHoursProxy"] = newHours
					}
				}); err != nil {
					return err
				}
			}
			if _, ok := tod["m_HoursPlayedNotPausedProxy"]; ok {
				tod["m_HoursPlayedNotPausedProxy"] = newHours
			}
		}
	}

	// Hour of the day: TimeProxy is the 0..1 position inside the day. Changing
	// the day alone keeps the current time of day.
	if e.Hour != nil {
		tod["m_TimeProxy"] = *e.Hour / 24
	}
	if e.Day != nil {
		tod["m_UniStormDayNumberProxy"] = float64(day)
		tod["m_UniStormDayCounterProxy"] = float64(day)
	}
	b, err := json.Marshal(tod)
	if err != nil {
		return fmt.Errorf("%s: m_TimeOfDay_Serialized", T(MsgEditApplyFailed))
	}
	g["m_TimeOfDay_Serialized"] = string(b)

	if delta == 0 {
		return nil
	}

	// Rest tracker and the "day the log rolls over" marker follow the day.
	if _, ok := g["m_RestSerialized"]; ok {
		if err := withDictEntry(g, "m_RestSerialized", func(m map[string]interface{}) {
			if _, ok := m["m_LastDisplayedDayNumberOnAwake"]; ok {
				m["m_LastDisplayedDayNumberOnAwake"] = float64(day)
			}
		}); err != nil {
			return err
		}
	}

	if log := deserialize(g, "m_LogSerialized"); log != nil {
		if _, ok := log["m_DayToLogEndOfDayInfo"]; ok {
			log["m_DayToLogEndOfDayInfo"] = float64(day)
		}
		// The journal has one entry per day. Rescale the numbers by the same
		// delta as the day counter so the calendar matches the new day and the
		// relative spacing of past entries is preserved.
		if list, ok := log["m_LogDayInfoList"].([]interface{}); ok {
			for _, it := range list {
				if m, ok := it.(map[string]interface{}); ok {
					if v, ok := m["m_DayNumber"].(float64); ok {
						m["m_DayNumber"] = v + float64(delta)
					}
				}
			}
		}
		b, err := json.Marshal(log)
		if err != nil {
			return fmt.Errorf("%s: m_LogSerialized", T(MsgEditApplyFailed))
		}
		g["m_LogSerialized"] = string(b)
	}

	return nil
}

// hoursSurvived returns the in-game hours played, the clock the day is derived
// from. It lives in m_TimeOfDay_Serialized and mirrors the info block.
func hoursSurvived(g map[string]interface{}) float64 {
	if tod := deserialize(g, "m_TimeOfDay_Serialized"); tod != nil {
		if v, ok := tod["m_HoursPlayedNotPausedProxy"].(float64); ok {
			return v
		}
	}
	return -1
}

// numOf reads a float field from a map, returning 0 when absent.
func numOf(m map[string]interface{}, key string) float64 {
	v, _ := m[key].(float64)
	return v
}

// playerSavePosition reads the player position used as spawn point for new
// items.
func playerSavePosition(g map[string]interface{}) []float64 {
	pm := deserialize(g, "m_PlayerManagerSerialized")
	if pm == nil {
		return nil
	}
	arr, _ := pm["m_SaveGamePosition"].([]interface{})
	if len(arr) != 3 {
		return nil
	}
	out := make([]float64, 3)
	for i := range out {
		v, ok := arr[i].(float64)
		if !ok {
			return nil
		}
		out[i] = v
	}
	return out
}

// applyInventoryEdit removes and adds gear entries in m_Inventory_Serialized.
func applyInventoryEdit(g map[string]interface{}, e SaveEdit) error {
	raw, ok := g["m_Inventory_Serialized"].(string)
	if !ok {
		return fmt.Errorf(T(MsgInventoryMissing))
	}
	inv, err := parseInventory(raw)
	if err != nil {
		return err
	}

	// Repair container volumes first, while indexes still match the list the
	// editor rendered. Removals below would shift them.
	if len(e.SetVolume) > 0 {
		for k, v := range e.SetVolume {
			idx, err := strconv.Atoi(k)
			if err != nil {
				return fmt.Errorf(T(MsgEditBadRequest))
			}
			if idx < 0 || idx >= len(inv.entries) {
				return fmt.Errorf(T(MsgItemIndexErr), idx)
			}
			if !setContainerVolume(inv.gear[idx], v) {
				return fmt.Errorf(T(MsgNotContainer), k)
			}
			inv.modified = true
		}
	}

	// Repair/dry selected items while indexes still match the rendered list.
	for _, i := range e.RepairItems {
		if i < 0 || i >= len(inv.entries) {
			return fmt.Errorf(T(MsgItemIndexErr), i)
		}
		if inv.repairItem(i) {
			inv.modified = true
		}
	}
	for _, i := range e.DryItems {
		if i < 0 || i >= len(inv.entries) {
			return fmt.Errorf(T(MsgItemIndexErr), i)
		}
		if inv.dryItem(i) {
			inv.modified = true
		}
	}

	// Remove entries by their original index.
	if len(e.RemoveItems) > 0 {
		seen := map[int]bool{}
		var idx []int
		for _, i := range e.RemoveItems {
			if i < 0 || i >= len(inv.entries) {
				return fmt.Errorf(T(MsgItemIndexErr), i)
			}
			if !seen[i] {
				seen[i] = true
				idx = append(idx, i)
			}
		}
		inv.removeIndexes(idx)
	}

	if len(e.AddItems) > 0 {
		units := 1.0
		if e.AddUnits != nil {
			units = *e.AddUnits
		}
		var hours float64
		if tod := deserialize(g, "m_TimeOfDay_Serialized"); tod != nil {
			hours, _ = tod["m_HoursPlayedNotPausedProxy"].(float64)
		}
		if err := inv.addItems(e.AddItems, units, hours, playerSavePosition(g), e.AddAmounts); err != nil {
			return err
		}
	}

	out, err := inv.Serialize()
	if err != nil {
		return err
	}
	g["m_Inventory_Serialized"] = out
	return nil
}

// encodeDictEntry compresses b with LZF and encodes it with base64,
// producing the format m_Dict values are stored in.
func encodeDictEntry(b []byte) (string, error) {
	comp := make([]byte, len(b)*2)
	n, err := lzf.Compress(b, comp)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(comp[:n]), nil
}

// editSaveBytes patches a raw (LZF-compressed) sandbox save. The result is
// validated by a decompress+parse round trip before being returned.
func editSaveBytes(raw []byte, e SaveEdit) ([]byte, error) {
	buf, err := lzfDecompress(raw)
	if err != nil {
		return nil, fmt.Errorf("decompress save: %w", err)
	}

	// The outer save is valid JSON: Unity's Infinity/NaN tokens only appear
	// inside the nested *_Serialized strings, so parse strictly to keep every
	// untouched entry byte-for-byte intact. Only the entries being edited are
	// parsed leniently (see parseLenientMap / withDictEntry).
	var top map[string]interface{}
	if err := json.Unmarshal(buf, &top); err != nil {
		return nil, fmt.Errorf("parse save: %w", err)
	}

	mDict, ok := top["m_Dict"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("save has no m_Dict")
	}

	// info: condition and survived hours shown by the game. Decode once; write
	// it back only after the global edit succeeds so a failure leaves the save
	// untouched.
	var info map[string]interface{}
	if e.Condition != nil || e.Day != nil {
		s, ok := mDict["info"].(string)
		if !ok {
			return nil, fmt.Errorf("%s: info", T(MsgEditApplyFailed))
		}
		info, err = decodeDictEntry(s)
		if err != nil {
			return nil, fmt.Errorf("decode info: %w", err)
		}
	}

	// global: condition, needs, afflictions and inventory.
	s, ok := mDict["global"].(string)
	if !ok {
		return nil, fmt.Errorf("%s: global", T(MsgEditApplyFailed))
	}
	g, err := decodeDictEntry(s)
	if err != nil {
		return nil, fmt.Errorf("decode global: %w", err)
	}
	if err := applyEdit(g, e); err != nil {
		return nil, err
	}
	if info != nil {
		if e.Condition != nil {
			info["m_Condition"] = *e.Condition
		}
		// Keep the info block's survived hours in sync with the clock.
		if e.Day != nil {
			if h := hoursSurvived(g); h >= 0 {
				info["m_HoursSurvived"] = h
			}
		}
		b, err := json.Marshal(info)
		if err != nil {
			return nil, fmt.Errorf("marshal info: %w", err)
		}
		enc, err := encodeDictEntry(b)
		if err != nil {
			return nil, fmt.Errorf("encode info: %w", err)
		}
		mDict["info"] = enc
	}

	b, err := json.Marshal(g)
	if err != nil {
		return nil, fmt.Errorf("marshal global: %w", err)
	}
	b = []byte(restoreUnityTokens(string(b)))
	enc, err := encodeDictEntry(b)
	if err != nil {
		return nil, fmt.Errorf("encode global: %w", err)
	}
	mDict["global"] = enc

	out, err := json.Marshal(top)
	if err != nil {
		return nil, fmt.Errorf("serialize save: %w", err)
	}
	comp := make([]byte, len(out)*2)
	cn, err := lzf.Compress(out, comp)
	if err != nil {
		return nil, fmt.Errorf("compress save: %w", err)
	}
	edited := comp[:cn]

	// Verify the result before writing anything.
	check, err := lzfDecompress(edited)
	if err != nil {
		return nil, fmt.Errorf("verify decompress: %w", err)
	}
	var checkTop map[string]interface{}
	if err := json.Unmarshal(check, &checkTop); err != nil {
		return nil, fmt.Errorf("verify parse: %w", err)
	}

	return edited, nil
}

// activeAfflictions returns the affliction keys currently active in a save.
func activeAfflictions(raw []byte) (map[string]bool, error) {
	buf, err := lzfDecompress(raw)
	if err != nil {
		return nil, err
	}
	top := parseLenientMap(string(buf))
	if top == nil {
		return nil, fmt.Errorf("parse save")
	}
	mDict, _ := top["m_Dict"].(map[string]interface{})
	g, err := decodeDictEntry(func() string { s, _ := mDict["global"].(string); return s }())
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, d := range afflictionDefs {
		out[d.Key] = afflictionActive(g, d.Key)
	}
	return out, nil
}

// writeFileAtomic writes data to dst via a temp file and rename, keeping the
// original file permissions.
func writeFileAtomic(dst string, data []byte) error {
	fi, err := os.Stat(dst)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, fi.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmpName, dst)
}

// findSandboxFile returns the first sandbox* file inside a backup folder.
func findSandboxFile(dir string) string {
	var sandboxFile string
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if d == nil || d.IsDir() {
			return nil
		}
		if strings.HasPrefix(d.Name(), "sandbox") {
			sandboxFile = path
			return filepath.SkipAll
		}
		return nil
	})
	return sandboxFile
}

// internalDir is the hidden subfolder for edit-safety snapshots. The backup
// list hides folders whose name starts with "_"; keep this in sync.
const internalDir = "_internal"

// newBackupDir returns a new timestamped backup folder path that does not exist yet.
func newBackupDir(backupRoot string) string {
	name := time.Now().Format("2006-01-02-15-04-05")
	dir := filepath.Join(backupRoot, name)
	for i := 1; ; i++ {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			break
		}
		dir = filepath.Join(backupRoot, fmt.Sprintf("%s-%d", name, i))
	}
	return dir
}

// snapshotLiveSave copies the current game save files into a new timestamped
// backup folder, so the state before an edit is always preserved.
func snapshotLiveSave() (string, error) {
	backupRoot, err := filepath.Abs(GetBackupFolder())
	if err != nil {
		return "", err
	}
	dataRoot, err := filepath.Abs(DataFolder)
	if err != nil {
		return "", err
	}

	// An edit would otherwise overwrite the very files this snapshot copies.
	if backupRoot == dataRoot {
		return "", fmt.Errorf("backup folder and game saves folder are the same: %s", backupRoot)
	}

	dir := newBackupDir(filepath.Join(backupRoot, internalDir))

	entries, err := os.ReadDir(dataRoot)
	if err != nil {
		return "", err
	}

	copied := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if StringOnList(e.Name(), IgnFileList) {
			continue
		}
		if copied == 0 {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return "", err
			}
		}
		src := filepath.Join(dataRoot, e.Name())
		dst := filepath.Join(dir, e.Name())
		if err := copyFileContents(src, dst); err != nil {
			// A partial snapshot is not a safe restore point: abort the edit.
			os.Remove(dst)
			os.RemoveAll(dir)
			return "", err
		}
		copied++
	}

	if copied == 0 {
		os.RemoveAll(dir)
		return "", fmt.Errorf("no save files to back up")
	}
	return dir, nil
}

// preserveBackupFolder copies a backup's save files into a new timestamped
// backup folder before the original is rewritten, so the pre-edit state is
// never lost.
func preserveBackupFolder(srcDir string) (string, error) {
	backupRoot, err := filepath.Abs(GetBackupFolder())
	if err != nil {
		return "", err
	}

	dir := newBackupDir(filepath.Join(backupRoot, internalDir))

	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return "", err
	}

	copied := 0
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), "info.") {
			continue
		}
		if copied == 0 {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return "", err
			}
		}
		dst := filepath.Join(dir, e.Name())
		if err := copyFileContents(filepath.Join(srcDir, e.Name()), dst); err != nil {
			// A partial pristine backup is not a safe fallback: abort the edit.
			os.Remove(dst)
			os.RemoveAll(dir)
			return "", err
		}
		copied++
	}

	if copied == 0 {
		os.RemoveAll(dir)
		return "", fmt.Errorf("no save files to preserve")
	}
	return dir, nil
}

// EditSave edits a backup save and applies it to the game saves folder.
// Both the current game files and the pristine selected backup are preserved
// before anything is overwritten.
func EditSave(id string, e SaveEdit) error {
	// 1. Back up the current game files before changing anything.
	if _, err := snapshotLiveSave(); err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}

	dir := filepath.Join(GetBackupFolder(), id)

	sandboxFile := findSandboxFile(dir)
	if sandboxFile == "" {
		return fmt.Errorf("sandbox save not found in backup")
	}

	raw, err := os.ReadFile(sandboxFile)
	if err != nil {
		return err
	}

	edited, err := editSaveBytes(raw, e)
	if err != nil {
		return err
	}

	// Preserve the selected backup before rewriting it for the UI.
	if _, err := preserveBackupFolder(dir); err != nil {
		return fmt.Errorf("preserve backup: %w", err)
	}

	// 2. Update the backup copy so the UI shows the edited values.
	if err := writeFileAtomic(sandboxFile, edited); err != nil {
		return err
	}

	// Drop cached metadata so the page shows the edited condition.
	os.Remove(filepath.Join(dir, "info.json"))
	bumpDataVersion()

	// 3. Apply the edited save to the game saves folder atomically. Only the
	// file that was actually edited is written; sibling save slots in the
	// backup are left untouched so they cannot be reverted to stale bytes.
	return Copy(sandboxFile, filepath.Join(DataFolder, filepath.Base(sandboxFile)))
}

// DoEditHandler handles POST /edit/{id} — edits a backup save and applies it
// to the game saves folder.
func DoEditHandler(w http.ResponseWriter, r *http.Request) {
	// Editing changes save files, so it must be an explicit same-origin POST.
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}

	if !isSameOrigin(r) {
		writeRestoreResult(w, http.StatusForbidden, restoreResult{Error: "forbidden"})
		return
	}

	var e SaveEdit
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		writeRestoreResult(w, http.StatusOK, restoreResult{Error: T(MsgEditBadRequest)})
		return
	}

	if e.Empty() {
		writeRestoreResult(w, http.StatusOK, restoreResult{Error: T(MsgEditEmpty)})
		return
	}

	if err := e.validate(); err != nil {
		writeRestoreResult(w, http.StatusOK, restoreResult{Error: err.Error()})
		return
	}

	ID := filepath.Base(r.URL.Path)

	if err := EditSave(ID, e); err != nil {
		writeRestoreResult(w, http.StatusOK, restoreResult{Error: err.Error()})
		return
	}

	writeRestoreResult(w, http.StatusOK, restoreResult{OK: true})
}
