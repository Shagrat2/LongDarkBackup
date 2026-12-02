package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"

	lzf "github.com/zhuyie/golzf"
)

type cacheItem struct {
	CacheVersion  int    `json:"cache_version,omitempty"`
	DisplayName   string `json:"display_name,omitempty"`
	GameMode      string `json:"game_mode,omitempty"`
	InternalName  string `json:"internal_name,omitempty"`
	Timestamp     string `json:"timestamp,omitempty"`
	XPMode        string `json:"xp_mode,omitempty"`
	Region        string `json:"region,omitempty"`
	Persona       string `json:"persona,omitempty"`
	Condition     string `json:"condition,omitempty"`
	HoursSurvived string `json:"hours_survived,omitempty"`
	WorldExplored string `json:"world_explored,omitempty"`
}

// cacheVersion is bumped when metadata parsing changes so stale info.json
// files are recomputed instead of showing old values.
const cacheVersion = 2

// formatSurvived renders hours survived as "<days> days HH:MM:SS". It counts
// total days, not the day of the month (the old code showed day-of-month).
func formatSurvived(hours float64) string {
	total := time.Duration(hours * float64(time.Hour))
	days := int(total / (24 * time.Hour))
	rem := total - time.Duration(days)*24*time.Hour
	return fmt.Sprintf("%d days %s", days, time.Unix(0, 0).UTC().Add(rem).Format("15:04:05"))
}

// type Timespan time.Duration

// func (t Timespan) Format(format string) string {
// 	return time.Unix(0, 0).UTC().Add(time.Duration(t)).Format(format)
// }

// loadData reads save metadata together with the screenshot.
func loadData(id string) (cacheItem, []byte, error) {
	return load(id, true, false)
}

// loadInfo reads save metadata without loading the screenshot.
func loadInfo(id string) (cacheItem, error) {
	data, _, err := load(id, false, false)
	return data, err
}

// loadInfoForce is like loadInfo but recomputes an outdated cache. Used by the
// save detail page so opening one save fixes its metadata without making the
// list or image requests recompute thousands of saves.
func loadInfoForce(id string) (cacheItem, error) {
	data, _, err := load(id, false, true)
	return data, err
}

func load(id string, withImage, force bool) (data cacheItem, img []byte, err error) {

	// Find get filename
	fFileName := ""

	fDir := filepath.Join(GetBackupFolder(), id)

	// Get cached info
	fInfoFile := filepath.Join(fDir, "info.json")
	fJpegFile := filepath.Join(fDir, "info.jpeg")

	// The cache is only valid while it is newer than the save it describes.
	// Without this an edited save keeps showing its pre-edit metadata.
	cacheValid := false
	if fi, statErr := os.Stat(fInfoFile); statErr == nil {
		cacheValid = true
		if sb := findSandboxFile(fDir); sb != "" {
			if sf, sbErr := os.Stat(sb); sbErr == nil && sf.ModTime().After(fi.ModTime()) {
				cacheValid = false
			}
		}
	}

	if cacheValid {
		var fInfoFileData []byte
		fInfoFileData, err = os.ReadFile(fInfoFile)
		if err != nil {
			return
		}

		// Get info
		err = json.Unmarshal(fInfoFileData, &data)
		if err != nil {
			return
		}

		// Only a forced load (the save detail page via loadInfoForce) recomputes
		// an outdated cache. The list and image paths keep using it so they do
		// not recompute thousands of saves.
		if data.CacheVersion < cacheVersion && force {
			cacheValid = false
		} else {
			if withImage {
				img, err = os.ReadFile(fJpegFile)
			}
			return
		}
	}

	fFileName = findSandboxFile(fDir)
	if fFileName == "" {
		err = fmt.Errorf("file not found")
		return
	}

	// Read file
	var raw []byte
	raw, err = os.ReadFile(fFileName)
	if err != nil {
		return
	}

	var decompressed []byte
	decompressed, err = lzfDecompress(raw)
	if err != nil {
		return
	}

	// Save to json
	var jData map[string]interface{}
	err = json.Unmarshal(decompressed, &jData)
	if err != nil {
		return
	}

	//=== Get info
	// m_DisplayName
	data.DisplayName, _ = jData["m_DisplayName"].(string)

	// m_GameMode
	data.GameMode, _ = jData["m_GameMode"].(string)

	// m_InternalName
	data.InternalName, _ = jData["m_InternalName"].(string)

	// m_Timestamp
	data.Timestamp, _ = jData["m_Timestamp"].(string)

	//=== Get ScreenShot
	mDict, ok := jData["m_Dict"].(map[string]interface{})
	if ok {

		//=== Info
		dInfo, ok := mDict["info"].(string)
		if ok {

			var bInfo []byte
			bInfo, err = base64.StdEncoding.DecodeString(dInfo)
			if err != nil {
				return
			}

			// Decompres obj
			var dInfo []byte
			dInfo, err = lzfDecompress(bInfo)
			if err != nil {
				return
			}

			var iOnfo map[string]interface{}
			err = json.Unmarshal(dInfo, &iOnfo)
			if err != nil {
				return
			}

			// m_XPMode
			data.XPMode, _ = iOnfo["m_XPMode"].(string)

			// m_Region
			data.Region, _ = iOnfo["m_Region"].(string)

			// m_Persona
			data.Persona, _ = iOnfo["m_Persona"].(string)

			// m_Condition
			fCondition, _ := iOnfo["m_Condition"].(float64)
			data.Condition = strconv.FormatFloat(fCondition, 'f', 2, 32)

			// m_HoursSurvived
			fHoursSurvived, _ := iOnfo["m_HoursSurvived"].(float64)
			data.HoursSurvived = formatSurvived(fHoursSurvived)

			// m_WorldExplored
			fWorldExplored, _ := iOnfo["m_WorldExplored"].(float64)
			data.WorldExplored = strconv.FormatFloat(fWorldExplored, 'f', 2, 32)
		}

		//=== ScreenShot
		dScreen, ok := mDict["screenshot"].(string)
		if ok {
			var bImg []byte
			bImg, err = base64.StdEncoding.DecodeString(dScreen)
			if err != nil {
				return
			}

			// Decompres obj
			var dImg []byte
			dImg, err = lzfDecompress(bImg)
			if err != nil {
				return
			}

			// Unmarshal
			jImg := make(map[string]interface{})
			err = json.Unmarshal(dImg, &jImg)
			if err != nil {
				return
			}

			// m_Encoded
			m_Encoded, ok := jImg["m_Encoded"].(string)
			if ok {
				img, err = base64.StdEncoding.DecodeString(m_Encoded)
				if err != nil {
					return
				}
			}

		}
	}

	// Save info.json
	data.CacheVersion = cacheVersion
	bInfo, sErr := json.Marshal(data)
	if sErr == nil {
		os.WriteFile(fInfoFile, bInfo, 0644)
	}

	// Write the screenshot whenever it was decoded. It is decoded even for the
	// list path; writing it only for withImage left new backups without a
	// thumbnail (a valid info.json then made the image handler skip it).
	if len(img) > 0 {
		os.WriteFile(fJpegFile, img, 0644)
	}

	return
}

// lzfDecompress decompresses LZF data. LZF can expand up to ~30:1, so the
// output buffer starts small and grows until the data fits.
func lzfDecompress(in []byte) ([]byte, error) {
	size := len(in) * 4
	if size < 4096 {
		size = 4096
	}
	for {
		buf := make([]byte, size)
		n, err := lzf.Decompress(in, buf)
		if err == nil {
			return buf[:n], nil
		}
		if err != lzf.ErrInsufficientBuffer || size > 1<<30 {
			return nil, err
		}
		size *= 2
	}
}

// decodeDictEntry decodes a base64+LZF entry from m_Dict into JSON map.
func decodeDictEntry(encoded string) (map[string]interface{}, error) {
	b, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	buf, err := lzfDecompress(b)
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	err = json.Unmarshal(buf, &m)
	return m, err
}

// deserialize parses a JSON string value from a map into a map.
func deserialize(m map[string]interface{}, key string) map[string]interface{} {
	s, _ := m[key].(string)
	if s == "" || s == "{}" || s == "[]" {
		return nil
	}
	var out map[string]interface{}
	if json.Unmarshal([]byte(lenientReplacer.Replace(s)), &out) != nil {
		return nil
	}
	return out
}

// hasLocations checks if a deserialized affliction has non-empty m_Locations array.
func hasLocations(m map[string]interface{}) bool {
	if m == nil {
		return false
	}
	locs, _ := m["m_Locations"].([]interface{})
	return len(locs) > 0
}

type GlobalData struct {
	Hunger      string
	Thirst      string
	Fatigue     string
	Freezing    string
	Afflictions []string
	// AfflictionDetails carries timers for the active afflictions.
	AfflictionDetails []AfflictionInfo

	// Raw values used by the save editor.
	Condition        float64
	ConditionMax     float64 // Misery caps max condition below 100
	CaloriesValue    float64
	CalorieMax       float64 // 2500 normally, 1500 with Sour Stomach
	ThirstValue      float64
	FatigueValue     float64
	FreezingValue    float64
	HasCalories      bool
	ActiveAffliction map[string]bool

	// Inventory holds the parsed gear list for the save editor.
	Inventory *Inventory

	// Time: in-game day number and hour of that day (0..24).
	DayNumber   int
	HourOfDay   float64
	HoursPlayed float64 // m_HoursPlayedNotPausedProxy, for food heat age
	WellFed     bool    // m_ElapsedHoursNotStarving >= 72

	// Timed buffs (hours remaining) from m_PlayerManagerSerialized.
	FreezingBuffHours float64
	FatigueBuffHours  float64
	RestBuffHours     float64
	Weather           string // current weather stage (Clear, Blizzard, ...)
}

// AfflictionInfo is one active affliction with its timer, when the save has one.
type AfflictionInfo struct {
	Name     string
	TimeLeft string // remaining time, e.g. "12.4 h"
	Elapsed  string // time already spent, used when there is no total
	RestLeft string // rest already spent, e.g. "8 h"
	RestNeed string // rest needed in total, e.g. "120 h"
}

// buildAfflictionDetails collects timers for every active affliction.
func buildAfflictionDetails(global map[string]interface{}, active map[string]bool) []AfflictionInfo {
	var out []AfflictionInfo

	add := func(name string, timeLeft, timeAll, restLeft, restNeed float64) {
		info := AfflictionInfo{Name: name}
		if timeLeft > 0 && timeAll > 0 {
			info.TimeLeft = fmtHours(timeLeft)
		} else if timeLeft > 0 {
			// No total duration: the value is time spent so far.
			info.Elapsed = fmtHours(timeLeft)
		}
		if restLeft > 0 {
			info.RestLeft = fmtHours(restLeft)
		}
		if restNeed > 0 {
			info.RestNeed = fmtHours(restNeed)
		}
		out = append(out, info)
	}

	num := func(m map[string]interface{}, k string) float64 {
		v, _ := m[k].(float64)
		return v
	}

	// Vector afflictions: parallel lists for locations, elapsed and duration.
	vector := func(key, name string, isActive bool) {
		m := deserialize(global, key)
		if !isActive || m == nil {
			return
		}
		elapsed := firstNum(m, "m_ElapsedHoursList")
		duration := firstNum(m, "m_DurationHoursList")
		rest := firstNum(m, "m_ElapsedRestList")
		restNeed := firstNum(m, "m_NumHoursRestForCureList")
		left := duration - elapsed
		if left < 0 {
			left = 0
		}
		add(name, left, duration, rest, restNeed)
	}

	vector("m_BloodLossSerialized", T(MsgBloodLoss), active["blood_loss"])
	vector("m_BrokenRibSerialized", T(MsgBrokenRibs), active["broken_ribs"])
	vector("m_InfectionRiskSerialized", T(MsgInfectionRisk), active["infection_risk"])
	vector("m_InfectionSerialized", T(MsgInfection), active["infection"])
	vector("m_SprainedAnkleSerialized", T(MsgSprainedAnkle), active["sprained_ankle"])
	vector("m_SprainedWristSerialized", T(MsgSprainedWrist), active["sprained_wrist"])

	// Simple elapsed/duration pairs.
	simple := func(key, name, activeKey string) {
		if !active[activeKey] {
			return
		}
		m := deserialize(global, key)
		if m == nil {
			return
		}
		elapsed := num(m, "m_ElapsedHours")
		duration := num(m, "m_DurationHours")
		left := duration - elapsed
		if left < 0 {
			left = 0
		}
		if left == 0 && duration == 0 {
			left = elapsed
		}
		add(name, left, duration, num(m, "m_ElapsedRest"), 0)
	}
	simple("m_BurnsSerialized", T(MsgBurns), "burns")
	simple("m_BurnsElectricSerialized", T(MsgElectricBurns), "electric_burns")
	simple("m_FoodPoisoningSerialized", T(MsgFoodPoisoning), "food_poisoning")
	simple("m_DysenterySerialized", T(MsgDysentery), "dysentery")

	// Hypothermia counts elapsed hours only.
	if active["hypothermia"] {
		if m := deserialize(global, "m_HypothermiaSerialized"); m != nil {
			add(T(MsgHypothermia), num(m, "m_ElapsedHours"), 0, 0, 0)
		}
	}

	// Suffocating counts down its own timer.
	if active["suffocating"] {
		if m := deserialize(global, "m_SuffocatingSerialized"); m != nil {
			add(T(MsgSuffocating), num(m, "m_TimeRemaining"), 0, 0, 0)
		}
	}

	// Afflictions without a timer still get an entry so the list stays full.
	for _, key := range []string{"frostbite", "sprain_pain", "intestinal_parasites", "scurvy", "headache", "insomnia", "severe_laceration"} {
		if active[key] {
			add(afflictionLabel(key), 0, 0, 0, 0)
		}
	}

	return out
}

// afflictionLabel returns the localized name for an affliction key.
func afflictionLabel(key string) string {
	for _, d := range afflictionDefs {
		if d.Key == key {
			return T(d.Msg)
		}
	}
	return key
}

// firstNum returns the first element of a numeric array value.
func firstNum(m map[string]interface{}, key string) float64 {
	arr, _ := m[key].([]interface{})
	if len(arr) == 0 {
		return 0
	}
	v, _ := arr[0].(float64)
	return v
}

// fmtHours formats an amount of game hours for display.
func fmtHours(h float64) string {
	switch {
	case h <= 0:
		return ""
	case h < 1:
		return fmt.Sprintf("%d %s", int(h*60+0.5), T(MsgUnitMin))
	default:
		return fmt.Sprintf("%.1f %s", h, T(MsgUnitHour))
	}
}

// asMap returns v as a map, decoding it when it is a JSON string.
func asMap(v interface{}) map[string]interface{} {
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	if s, ok := v.(string); ok {
		return parseLenientMap(s)
	}
	return nil
}

// calorieMax returns the maximum calorie store: 2500 normally, 1500 while the
// Misery "Sour Stomach" affliction is active (it reduces the store by 1000).
func calorieMax(global map[string]interface{}) float64 {
	if mgr := asMap(global["m_MiseryManagerSerialized"]); mgr != nil {
		stage, _ := mgr["m_CurrentStage"].(float64)
		if stages, ok := mgr["m_MiseryStages"].([]interface{}); ok {
			for i := 0; i <= int(stage) && i < len(stages); i++ {
				affs, _ := asMap(stages[i])["m_Afflictions"].([]interface{})
				for _, a := range affs {
					if s, _ := a.(string); s == "SourStomach" {
						return 1500
					}
				}
			}
		}
	}
	return 2500
}

// miseryConditionMax returns the highest Condition the player can reach, per
// the game's rules (The Long Dark wiki, "Condition"): 100% minus permanent
// frostbite (-10% per active frostbitten location), active burns (-25%),
// active electric burns (-25%), and intestinal parasites (-40% on Misery).
// Misery afflictions such as Diminished Form do NOT lower the max Condition,
// so an empty frostbite list and no burns/parasites means the cap is 100%.
func miseryConditionMax(global map[string]interface{}) float64 {
	max := 100.0
	if fb := deserialize(global, "m_FrostbiteSerialized"); fb != nil {
		if locs, ok := fb["m_LocationsWithActiveFrostbite"].([]interface{}); ok {
			max -= 10 * float64(len(locs))
		}
	}
	if deserialize(global, "m_BurnsSerialized") != nil {
		max -= 25
	}
	if deserialize(global, "m_BurnsElectricSerialized") != nil {
		max -= 25
	}
	if p := deserialize(global, "m_IntestinalParasitesSerialized"); p != nil {
		if has, _ := p["m_HasParasites"].(bool); has {
			max -= 40
		}
	}
	if max < 1 {
		max = 1
	}
	return max
}

// initFromGlobal fills raw editor values from the decoded global dict.
func (gd *GlobalData) initFromGlobal(global map[string]interface{}) {
	if m := deserialize(global, "m_Condition_Serialized"); m != nil {
		if v, ok := m["m_CurrentHPProxy"].(float64); ok {
			gd.Condition = v
		}
	}
	gd.ConditionMax = miseryConditionMax(global)
	gd.CalorieMax = calorieMax(global)
	if m := deserialize(global, "m_Hunger_Serialized"); m != nil {
		if v, ok := m["m_CurrentReserveCaloriesProxy"].(float64); ok {
			gd.CaloriesValue = v
			gd.HasCalories = true
		}
	}
	if m := deserialize(global, "m_Thirst_Serialized"); m != nil {
		if v, ok := m["m_CurrentThirstProxy"].(float64); ok {
			gd.ThirstValue = v
		}
	}
	if m := deserialize(global, "m_Fatigue_Serialized"); m != nil {
		if v, ok := m["m_CurrentFatigueProxy"].(float64); ok {
			gd.FatigueValue = v
		}
	}
	if m := deserialize(global, "m_Freezing_Serialized"); m != nil {
		if v, ok := m["m_CurrentFreezingProxy"].(float64); ok {
			gd.FreezingValue = v
		}
	}
	if wf := deserialize(global, "m_WellFedSerialized"); wf != nil {
		if v, ok := wf["m_ElapsedHoursNotStarving"].(float64); ok {
			gd.WellFed = v >= wellFedThresholdHours
		}
	}
	if pm := deserialize(global, "m_PlayerManagerSerialized"); pm != nil {
		if v, ok := pm["m_FreezingBuffHoursRemaining"].(float64); ok {
			gd.FreezingBuffHours = v
		}
		if v, ok := pm["m_FatigueBuffHoursRemaining"].(float64); ok {
			gd.FatigueBuffHours = v
		}
		if v, ok := pm["m_ConditionRestBuffHoursRemaining"].(float64); ok {
			gd.RestBuffHours = v
		}
	}
	if w := deserialize(global, "m_Weather_Serialized"); w != nil {
		if s, ok := w["m_WeatherStageProxy"].(string); ok {
			gd.Weather = s
		}
	}
	gd.ActiveAffliction = map[string]bool{}
	for _, d := range afflictionDefs {
		gd.ActiveAffliction[d.Key] = afflictionActive(global, d.Key)
	}
	if tod := deserialize(global, "m_TimeOfDay_Serialized"); tod != nil {
		if d, ok := tod["m_UniStormDayNumberProxy"].(float64); ok {
			gd.DayNumber = int(d)
		}
		if tp, ok := tod["m_TimeProxy"].(float64); ok {
			gd.HourOfDay = math.Round(tp*24*100) / 100
		}
		if hp, ok := tod["m_HoursPlayedNotPausedProxy"].(float64); ok {
			gd.HoursPlayed = hp
		}
	}
	if invRaw, ok := global["m_Inventory_Serialized"].(string); ok {
		if inv, err := parseInventory(invRaw); err == nil {
			gd.Inventory = inv
		}
	}
}

func loadGlobalData(id string) (gd GlobalData) {
	fDir := filepath.Join(GetBackupFolder(), id)

	sandboxFile := findSandboxFile(fDir)
	if sandboxFile == "" {
		return
	}

	raw, err := os.ReadFile(sandboxFile)
	if err != nil {
		return
	}
	buf, err := lzfDecompress(raw)
	if err != nil {
		return
	}

	var top map[string]interface{}
	if json.Unmarshal(buf, &top) != nil {
		return
	}
	mDict, _ := top["m_Dict"].(map[string]interface{})
	if mDict == nil {
		return
	}

	globalEncoded, _ := mDict["global"].(string)
	if globalEncoded == "" {
		return
	}
	global, err := decodeDictEntry(globalEncoded)
	if err != nil {
		return
	}

	// Raw values for the save editor
	gd.initFromGlobal(global)
	gd.AfflictionDetails = buildAfflictionDetails(global, gd.ActiveAffliction)

	// ── Basic stats ──
	if m := deserialize(global, "m_Hunger_Serialized"); m != nil {
		v, _ := m["m_NumHoursStarving"].(float64)
		if v > 0 {
			gd.Hunger = fmt.Sprintf("%.1f %s", v, T(MsgStarvingHours))
		} else {
			gd.Hunger = T(MsgFed)
		}
	}

	if m := deserialize(global, "m_Thirst_Serialized"); m != nil {
		v, _ := m["m_CurrentThirstProxy"].(float64)
		gd.Thirst = fmt.Sprintf("%.0f%%", v)
	}

	if m := deserialize(global, "m_Fatigue_Serialized"); m != nil {
		v, _ := m["m_CurrentFatigueProxy"].(float64)
		gd.Fatigue = fmt.Sprintf("%.0f%%", v)
	}

	if m := deserialize(global, "m_Freezing_Serialized"); m != nil {
		v, _ := m["m_CurrentFreezingProxy"].(float64)
		gd.Freezing = fmt.Sprintf("%.0f%%", v)
	}

	// ── Afflictions ──

	// Blood loss
	if hasLocations(deserialize(global, "m_BloodLossSerialized")) {
		gd.Afflictions = append(gd.Afflictions, T(MsgBloodLoss))
	}

	// Broken ribs
	if hasLocations(deserialize(global, "m_BrokenRibSerialized")) {
		gd.Afflictions = append(gd.Afflictions, T(MsgBrokenRibs))
	}

	// Burns
	if m := deserialize(global, "m_BurnsSerialized"); m != nil {
		gd.Afflictions = append(gd.Afflictions, T(MsgBurns))
	}

	// Electric burns
	if m := deserialize(global, "m_BurnsElectricSerialized"); m != nil {
		gd.Afflictions = append(gd.Afflictions, T(MsgElectricBurns))
	}

	// Frostbite
	if m := deserialize(global, "m_FrostbiteSerialized"); m != nil {
		locs, _ := m["m_LocationsWithActiveFrostbite"].([]interface{})
		if len(locs) > 0 {
			gd.Afflictions = append(gd.Afflictions, T(MsgFrostbite))
		}
	}

	// Sprained ankle
	if hasLocations(deserialize(global, "m_SprainedAnkleSerialized")) {
		gd.Afflictions = append(gd.Afflictions, T(MsgSprainedAnkle))
	}

	// Sprained wrist
	if hasLocations(deserialize(global, "m_SprainedWristSerialized")) {
		gd.Afflictions = append(gd.Afflictions, T(MsgSprainedWrist))
	}

	// Sprain pain
	if m := deserialize(global, "m_SprainPainSerialized"); m != nil {
		locs, _ := m["m_Locations"].([]interface{})
		if len(locs) > 0 {
			gd.Afflictions = append(gd.Afflictions, T(MsgSprainPain))
		}
	}

	// Food poisoning
	if m := deserialize(global, "m_FoodPoisoningSerialized"); m != nil {
		cause, _ := m["m_CauseLocID"].(string)
		if cause != "" {
			gd.Afflictions = append(gd.Afflictions, T(MsgFoodPoisoning))
		}
	}

	// Dysentery
	if m := deserialize(global, "m_DysenterySerialized"); m != nil {
		if _, ok := m["m_DurationHours"]; ok {
			gd.Afflictions = append(gd.Afflictions, T(MsgDysentery))
		}
	}

	// Infection risk
	if hasLocations(deserialize(global, "m_InfectionRiskSerialized")) {
		gd.Afflictions = append(gd.Afflictions, T(MsgInfectionRisk))
	}

	// Infection
	if hasLocations(deserialize(global, "m_InfectionSerialized")) {
		gd.Afflictions = append(gd.Afflictions, T(MsgInfection))
	}

	// Hypothermia
	if m := deserialize(global, "m_HypothermiaSerialized"); m != nil {
		if v, _ := m["m_ElapsedHours"].(float64); v > 0 {
			gd.Afflictions = append(gd.Afflictions, T(MsgHypothermia))
		}
	}

	// Intestinal parasites
	if m := deserialize(global, "m_IntestinalParasitesSerialized"); m != nil {
		if hasP, _ := m["m_HasParasites"].(bool); hasP {
			gd.Afflictions = append(gd.Afflictions, T(MsgIntestinalPar))
		}
	}

	// Scurvy
	if m, _ := global["m_ScurvySerialized"].(map[string]interface{}); m != nil {
		enabled, _ := m["m_Enabled"].(bool)
		repaired, _ := m["m_Repaired"].(bool)
		if enabled && !repaired {
			gd.Afflictions = append(gd.Afflictions, T(MsgScurvy))
		}
	}

	// Headache
	if m := deserialize(global, "m_HeadacheSerialized"); m != nil {
		list, _ := m["m_ListOfParamData"].([]interface{})
		if len(list) > 0 {
			gd.Afflictions = append(gd.Afflictions, T(MsgHeadache))
		}
	}

	// Insomnia
	if m := deserialize(global, "m_InsomniaSerialized"); m != nil {
		list, _ := m["m_ListOfParamData"].([]interface{})
		if len(list) > 0 {
			gd.Afflictions = append(gd.Afflictions, T(MsgInsomnia))
		}
	}

	// Severe laceration
	if m, _ := global["m_SevereLacerationSerialized"].(map[string]interface{}); len(m) > 0 {
		active, _ := m["m_IsActive"].(bool)
		if active {
			gd.Afflictions = append(gd.Afflictions, T(MsgSevereLac))
		}
	}

	// Suffocating
	if m := deserialize(global, "m_SuffocatingSerialized"); m != nil {
		gd.Afflictions = append(gd.Afflictions, T(MsgSuffocating))
	}

	// Misery mode afflictions (permanent debuffs)
	if m, _ := global["m_MiseryManagerSerialized"].(map[string]interface{}); m != nil {
		curStage, _ := m["m_CurrentStage"].(float64)
		stages, _ := m["m_MiseryStages"].([]interface{})
		for i, st := range stages {
			if i >= int(curStage) {
				break
			}
			stMap, _ := st.(map[string]interface{})
			if stMap == nil {
				continue
			}
			affs, _ := stMap["m_Afflictions"].([]interface{})
			for _, a := range affs {
				name, _ := a.(string)
				if tr := miseryAfflictionName(name); tr != "" {
					gd.Afflictions = append(gd.Afflictions, tr)
					gd.AfflictionDetails = append(gd.AfflictionDetails, AfflictionInfo{Name: tr})
				}
			}
		}
	}

	return
}

var miseryKeys = map[string]string{
	"WeakConstitution": MsgWeakConst,
	"WeakJoints":       MsgWeakJoints,
	"SourStomach":      MsgSourStomach,
	"PoorCirculation":  MsgPoorCirc,
	"UnsettledSleep":   MsgUnsettledSleep,
	"BrokenBody":       MsgBrokenBody,
}

func miseryAfflictionName(key string) string {
	if msgKey, ok := miseryKeys[key]; ok {
		return T(msgKey)
	}
	if key != "" {
		return key
	}
	return ""
}
