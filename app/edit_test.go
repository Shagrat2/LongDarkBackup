package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lzf "github.com/zhuyie/golzf"
)

func compressForTest(t *testing.T, b []byte) []byte {
	t.Helper()
	comp := make([]byte, len(b)*2)
	n, err := lzf.Compress(b, comp)
	if err != nil {
		t.Fatal(err)
	}
	return comp[:n]
}

// decoyShot mimics a base64 m_Dict value containing "Infinity" and "NaN"
// substrings: lenient parsing must never corrupt such string values.
const decoyShot = "InfinityNaN==xxxx"

func ptr(v float64) *float64 { return &v }

// makeSaveBytes builds a synthetic LZF-compressed sandbox save with a sick
// character: low condition, low needs and several active afflictions.
func makeSaveBytes(t *testing.T) []byte {
	t.Helper()
	return compressForTest(t, makeSaveJSON(t))
}

func makeSaveJSON(t *testing.T) []byte {
	t.Helper()

	entry := func(m map[string]interface{}) string {
		t.Helper()
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return mustEncodeEntry(t, b)
	}

	global := map[string]interface{}{
		"m_Condition_Serialized":          `{"m_CurrentHPProxy":12.5,"m_CanPlayNearDeathMusic":true,"m_ConditionLevelForPreviousVoiceOver":"Dying"}`,
		"m_Hunger_Serialized":             `{"m_CurrentReserveCaloriesProxy":100.0,"m_NumHoursStarving":5.0}`,
		"m_Thirst_Serialized":             `{"m_CurrentThirstProxy":3.0}`,
		"m_Fatigue_Serialized":            `{"m_CurrentFatigueProxy":20.0}`,
		"m_Freezing_Serialized":           `{"m_CurrentFreezingProxy":40.0}`,
		"m_BloodLossSerialized":           `{"m_Locations":[1,2],"m_CausesLocIDs":["GAMEPLAY_BloodLoss"]}`,
		"m_InfectionRiskSerialized":       `{"m_CommentTime":Infinity,"m_Locations":[5],"m_CausesLocIDs":["GAMEPLAY_SevereLacerations"]}`,
		"m_InfectionSerialized":           `{"m_Locations":[3]}`,
		"m_SprainedAnkleSerialized":       `{"m_Locations":[1],"m_CausesLocIDs":["GAMEPLAY_Sprain"]}`,
		"m_FoodPoisoningSerialized":       `{"m_CauseLocID":"GAMEPLAY_TaintedFood"}`,
		"m_DysenterySerialized":           `{"m_DurationHours":10.0,"m_CleanWaterConsumedLiters":1.0}`,
		"m_HypothermiaSerialized":         `{"m_ElapsedHours":3.5}`,
		"m_BurnsSerialized":               `{"m_Locations":[1]}`,
		"m_BurnsElectricSerialized":       `{"m_Locations":[2]}`,
		"m_SuffocatingSerialized":         `{"m_TimeLeft":5.0}`,
		"m_FrostbiteSerialized":           `{"m_LocationsWithActiveFrostbite":[1],"m_LocationsWithFrostbiteRisk":[2],"m_LocationsCurrentFrostbiteDamage":[1.0,2.0,3.0]}`,
		"m_IntestinalParasitesSerialized": `{"m_HasParasites":true,"m_DayToAllowNextDose":10}`,
		"m_ScurvySerialized":              map[string]interface{}{"m_Enabled": true, "m_Repaired": false},
		"m_SevereLacerationSerialized":    map[string]interface{}{"m_IsActive": true, "m_CauseLocID": "GAMEPLAY_CougarAttack"},
	}

	top := map[string]interface{}{
		"m_Dict": map[string]interface{}{
			"info":       entry(map[string]interface{}{"m_Condition": float64(12), "m_Region": "RuralRegion"}),
			"global":     entry(global),
			"screenshot": decoyShot,
		},
		"m_DisplayName": "TestSave",
	}

	b, err := json.Marshal(top)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustEncodeEntry(t *testing.T, b []byte) string {
	t.Helper()
	enc, err := encodeDictEntry(b)
	if err != nil {
		t.Fatal(err)
	}
	return enc
}

func parseEdited(t *testing.T, edited []byte) (info, global map[string]interface{}) {
	t.Helper()
	buf := make([]byte, len(edited)*10)
	n, err := lzf.Decompress(edited, buf)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]interface{}
	if err := json.Unmarshal(buf[:n], &top); err != nil {
		t.Fatal(err)
	}
	mDict, ok := top["m_Dict"].(map[string]interface{})
	if !ok {
		t.Fatal("no m_Dict in edited save")
	}
	info, err = decodeDictEntry(mDict["info"].(string))
	if err != nil {
		t.Fatal(err)
	}
	global, err = decodeDictEntry(mDict["global"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return info, global
}

// rawDictText returns the decoded (JSON text) form of an m_Dict entry.
func rawDictText(t *testing.T, edited []byte, key string) string {
	t.Helper()
	buf := make([]byte, len(edited)*10)
	n, err := lzf.Decompress(edited, buf)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]interface{}
	if err := json.Unmarshal(buf[:n], &top); err != nil {
		t.Fatal(err)
	}
	mDict := top["m_Dict"].(map[string]interface{})
	b, err := base64.StdEncoding.DecodeString(mDict[key].(string))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, len(b)*10)
	n, err = lzf.Decompress(b, out)
	if err != nil {
		t.Fatal(err)
	}
	return string(out[:n])
}

// rawTopText returns the decompressed top-level JSON of an edited save.
func rawTopText(t *testing.T, edited []byte) string {
	t.Helper()
	buf := make([]byte, len(edited)*10)
	n, err := lzf.Decompress(edited, buf)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf[:n])
}

func subEntry(t *testing.T, m map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	s, ok := m[key].(string)
	if !ok {
		t.Fatalf("%s is not a serialized string", key)
	}
	out := parseLenientMap(s)
	if out == nil {
		t.Fatalf("%s did not parse", key)
	}
	return out
}

func num(t *testing.T, m map[string]interface{}, key string) float64 {
	t.Helper()
	v, ok := m[key].(float64)
	if !ok {
		t.Fatalf("%s is not a number: %#v", key, m[key])
	}
	return v
}

func condOf(t *testing.T, edited []byte) (float64, float64) {
	t.Helper()
	info, global := parseEdited(t, edited)
	c1, _ := info["m_Condition"].(float64)
	cond := subEntry(t, global, "m_Condition_Serialized")
	c2, _ := cond["m_CurrentHPProxy"].(float64)
	return c1, c2
}

// ── editSaveBytes ──

func TestEditConditionOnly(t *testing.T) {
	edited, err := editSaveBytes(makeSaveBytes(t), SaveEdit{Condition: ptr(42.5)})
	if err != nil {
		t.Fatal(err)
	}

	c1, c2 := condOf(t, edited)
	if c1 != 42.5 || c2 != 42.5 {
		t.Fatalf("condition = (%v, %v), want (42.5, 42.5)", c1, c2)
	}

	// Other parameters untouched.
	_, global := parseEdited(t, edited)
	if v := num(t, subEntry(t, global, "m_Thirst_Serialized"), "m_CurrentThirstProxy"); v != 3 {
		t.Fatalf("thirst = %v, want 3", v)
	}
	blood := subEntry(t, global, "m_BloodLossSerialized")
	if locs, _ := blood["m_Locations"].([]interface{}); len(locs) != 2 {
		t.Fatalf("blood loss locations should be untouched, got %v", blood["m_Locations"])
	}

	// Near-death voice-over state is not reset below 100%.
	condEntry := subEntry(t, global, "m_Condition_Serialized")
	if v, _ := condEntry["m_CanPlayNearDeathMusic"].(bool); !v {
		t.Fatal("m_CanPlayNearDeathMusic should stay true below 100%")
	}
}

func TestEditCondition100OnlyChangesHP(t *testing.T) {
	edited, err := editSaveBytes(makeSaveBytes(t), SaveEdit{Condition: ptr(100)})
	if err != nil {
		t.Fatal(err)
	}
	_, global := parseEdited(t, edited)
	cond := subEntry(t, global, "m_Condition_Serialized")
	if v := num(t, cond, "m_CurrentHPProxy"); v != 100 {
		t.Fatalf("HP = %v, want 100", v)
	}
	// The editor must not touch the voice-over / near-death flags: changing them
	// is what made the game kill the character at 100%.
	if v, _ := cond["m_CanPlayNearDeathMusic"].(bool); !v {
		t.Fatal("m_CanPlayNearDeathMusic must stay untouched (true)")
	}
	if v, _ := cond["m_ConditionLevelForPreviousVoiceOver"].(string); v != "Dying" {
		t.Fatalf("voice-over level = %q, want untouched Dying", v)
	}
}

func TestEditNeeds(t *testing.T) {
	edited, err := editSaveBytes(makeSaveBytes(t), SaveEdit{
		Calories: ptr(2000),
		Thirst:   ptr(80),
		Fatigue:  ptr(90),
		Freezing: ptr(15),
	})
	if err != nil {
		t.Fatal(err)
	}

	_, global := parseEdited(t, edited)

	hunger := subEntry(t, global, "m_Hunger_Serialized")
	if v := num(t, hunger, "m_CurrentReserveCaloriesProxy"); v != 2000 {
		t.Fatalf("calories = %v, want 2000", v)
	}
	if _, ok := hunger["m_NumHoursStarving"]; ok {
		t.Fatal("m_NumHoursStarving should be removed when fed")
	}
	if v := num(t, subEntry(t, global, "m_Thirst_Serialized"), "m_CurrentThirstProxy"); v != 80 {
		t.Fatalf("thirst = %v, want 80", v)
	}
	if v := num(t, subEntry(t, global, "m_Fatigue_Serialized"), "m_CurrentFatigueProxy"); v != 90 {
		t.Fatalf("fatigue = %v, want 90", v)
	}
	if v := num(t, subEntry(t, global, "m_Freezing_Serialized"), "m_CurrentFreezingProxy"); v != 15 {
		t.Fatalf("freezing = %v, want 15", v)
	}

	// Condition is untouched when not requested.
	if c1, c2 := condOf(t, edited); c1 != 12 || c2 != 12.5 {
		t.Fatalf("condition = (%v, %v), want (12, 12.5)", c1, c2)
	}
}

func TestEditZeroCaloriesKeepsStarving(t *testing.T) {
	edited, err := editSaveBytes(makeSaveBytes(t), SaveEdit{Calories: ptr(0)})
	if err != nil {
		t.Fatal(err)
	}
	_, global := parseEdited(t, edited)
	hunger := subEntry(t, global, "m_Hunger_Serialized")
	if v := num(t, hunger, "m_CurrentReserveCaloriesProxy"); v != 0 {
		t.Fatalf("calories = %v, want 0", v)
	}
	if v := num(t, hunger, "m_NumHoursStarving"); v != 5 {
		t.Fatalf("starving hours = %v, want 5 (untouched)", v)
	}
}

func TestEditAfflictionsOff(t *testing.T) {
	edited, err := editSaveBytes(makeSaveBytes(t), SaveEdit{Afflictions: map[string]bool{
		"blood_loss":           false,
		"infection_risk":       false,
		"food_poisoning":       false,
		"dysentery":            false,
		"hypothermia":          false,
		"intestinal_parasites": false,
		"scurvy":               false,
		"severe_laceration":    false,
		"burns":                false,
		"electric_burns":       false,
		"suffocating":          false,
		"frostbite":            false,
	}})
	if err != nil {
		t.Fatal(err)
	}

	_, global := parseEdited(t, edited)

	if locs, _ := subEntry(t, global, "m_BloodLossSerialized")["m_Locations"].([]interface{}); len(locs) != 0 {
		t.Fatalf("blood loss locations not cleared: %v", locs)
	}
	if locs, _ := subEntry(t, global, "m_InfectionRiskSerialized")["m_Locations"].([]interface{}); len(locs) != 0 {
		t.Fatalf("infection risk locations not cleared: %v", locs)
	}
	if v, _ := subEntry(t, global, "m_FoodPoisoningSerialized")["m_CauseLocID"].(string); v != "" {
		t.Fatalf("food poisoning cause = %q, want empty", v)
	}
	if _, ok := subEntry(t, global, "m_DysenterySerialized")["m_DurationHours"]; ok {
		t.Fatal("dysentery m_DurationHours should be removed")
	}
	if v := num(t, subEntry(t, global, "m_HypothermiaSerialized"), "m_ElapsedHours"); v != 0 {
		t.Fatalf("hypothermia elapsed = %v, want 0", v)
	}
	if _, ok := subEntry(t, global, "m_IntestinalParasitesSerialized")["m_HasParasites"]; ok {
		t.Fatal("m_HasParasites should be removed")
	}
	if v, _ := global["m_ScurvySerialized"].(map[string]interface{})["m_Repaired"].(bool); !v {
		t.Fatal("scurvy should be repaired")
	}
	if v, _ := global["m_SevereLacerationSerialized"].(map[string]interface{})["m_IsActive"].(bool); v {
		t.Fatal("severe laceration should be inactive")
	}
	for _, key := range []string{"m_BurnsSerialized", "m_BurnsElectricSerialized", "m_SuffocatingSerialized"} {
		if v, _ := global[key].(string); v != "{}" {
			t.Fatalf("%s = %q, want {}", key, v)
		}
	}
	if locs, _ := subEntry(t, global, "m_FrostbiteSerialized")["m_LocationsWithActiveFrostbite"].([]interface{}); len(locs) != 0 {
		t.Fatalf("frostbite locations not cleared: %v", locs)
	}

	// Untouched afflictions stay as they were.
	if locs, _ := subEntry(t, global, "m_InfectionSerialized")["m_Locations"].([]interface{}); len(locs) != 1 {
		t.Fatalf("infection should stay active, got %v", locs)
	}
}

func TestEditAfflictionsOn(t *testing.T) {
	// Start from a clean save.
	clean := makeSaveBytes(t)
	cleared, err := editSaveBytes(clean, SaveEdit{Afflictions: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	_ = cleared

	// Turn every affliction on in one go.
	on := map[string]bool{}
	for _, d := range afflictionDefs {
		on[d.Key] = true
	}
	edited, err := editSaveBytes(clean, SaveEdit{Afflictions: on})
	if err != nil {
		t.Fatal(err)
	}

	active, err := activeAfflictions(edited)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range afflictionDefs {
		if !active[d.Key] {
			t.Errorf("%s should be active", d.Key)
		}
	}

	// Then turn them all off again and verify none is active.
	off := map[string]bool{}
	for _, d := range afflictionDefs {
		off[d.Key] = false
	}
	edited2, err := editSaveBytes(edited, SaveEdit{Afflictions: off})
	if err != nil {
		t.Fatal(err)
	}
	active, err = activeAfflictions(edited2)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range afflictionDefs {
		if active[d.Key] {
			t.Errorf("%s should be inactive after clearing", d.Key)
		}
	}
}

func TestEditPreservesStrings(t *testing.T) {
	edited, err := editSaveBytes(makeSaveBytes(t), SaveEdit{
		Condition:   ptr(100),
		Afflictions: map[string]bool{"infection_risk": false},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Unity's Infinity tokens survive the round trip (nested JSON is escaped).
	if raw := rawDictText(t, edited, "global"); !strings.Contains(raw, `m_CommentTime\":Infinity`) {
		t.Fatalf("Infinity token was not preserved: %s", raw[:min(len(raw), 400)])
	}
	// Base64 string values with "Infinity"/"NaN" substrings are not corrupted.
	top := rawTopText(t, edited)
	if !strings.Contains(top, `"screenshot":"`+decoyShot+`"`) {
		t.Fatalf("screenshot string value was corrupted: %s", top[:min(len(top), 400)])
	}
}

// TestEditPreservesUntouchedInfinity verifies that an entry the user did not
// edit keeps Unity's Infinity token instead of being rewritten as 1e38.
func TestEditPreservesUntouchedInfinity(t *testing.T) {
	global := map[string]interface{}{
		"m_Condition_Serialized":  `{"m_CurrentHPProxy":12}`,
		"m_EnergyBoostSerialized": `{"m_LastUsageTimeInGameHours":-Infinity}`,
	}
	top := map[string]interface{}{
		"m_Dict": map[string]interface{}{
			"info":   mustEncodeEntry(t, []byte(`{"m_Condition":12}`)),
			"global": mustEncodeEntry(t, mustJSON(t, global)),
		},
	}
	raw := compressForTest(t, mustJSON(t, top))
	edited, err := editSaveBytes(raw, SaveEdit{Condition: ptr(100)})
	if err != nil {
		t.Fatal(err)
	}

	g := rawDictText(t, edited, "global")
	if strings.Contains(g, "-1e38") || strings.Contains(g, "-1e+38") {
		t.Fatalf("untouched Infinity token was rewritten: %s", g)
	}
	if !strings.Contains(g, `m_LastUsageTimeInGameHours\":-Infinity`) {
		t.Fatalf("untouched Infinity token was lost: %s", g)
	}
}

// TestEditCaloriesClearsStarvationFields verifies that setting calories mirrors
// a real fed save: the calorie proxy is set, and the starvation timer/flag are
// removed (a real fed save omits them).
func TestEditCaloriesClearsStarvationFields(t *testing.T) {
	edited, err := editSaveBytes(makeSaveBytes(t), SaveEdit{Calories: ptr(2000)})
	if err != nil {
		t.Fatal(err)
	}
	_, global := parseEdited(t, edited)
	h := subEntry(t, global, "m_Hunger_Serialized")
	if v, _ := h["m_CurrentReserveCaloriesProxy"].(float64); v != 2000 {
		t.Fatalf("calories = %v, want 2000", h["m_CurrentReserveCaloriesProxy"])
	}
	if _, ok := h["m_NumHoursStarving"]; ok {
		t.Fatal("m_NumHoursStarving should be removed when fed")
	}
	if _, ok := h["m_StarvingInLog"]; ok {
		t.Fatal("m_StarvingInLog should be removed when fed")
	}
	if lvl, ok := h["m_HungerLevelForPreviousVoiceOver"].(string); ok && lvl == "Starving" {
		t.Fatal("hunger level must not stay Starving")
	}
}

// TestValidatePerFieldLimits checks each field uses its own range.
func TestValidatePerFieldLimits(t *testing.T) {
	v := func(f float64) *float64 { return &f }
	if err := (SaveEdit{Calories: v(2500)}).validate(); err != nil {
		t.Fatalf("calories 2500 should be allowed: %v", err)
	}
	if err := (SaveEdit{Calories: v(2501)}).validate(); err == nil {
		t.Fatal("calories above 2500 must be rejected")
	}
	if err := (SaveEdit{Condition: v(101)}).validate(); err == nil {
		t.Fatal("condition above 100 must be rejected")
	}
	if err := (SaveEdit{Thirst: v(-1)}).validate(); err == nil {
		t.Fatal("negative thirst must be rejected")
	}
}

// ── Handler tests ──

func editFixture(t *testing.T) (id, backups, data, sandboxPath string) {
	t.Helper()
	backups = t.TempDir()
	data = t.TempDir()
	SetBackupFolder(backups)
	DataFolder = data

	id = "2026-01-01-00-00-00"
	dir := filepath.Join(backups, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	sandboxPath = filepath.Join(dir, "sandbox")
	if err := os.WriteFile(sandboxPath, makeSaveBytes(t), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "info.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}

	// Current live save files.
	if err := os.WriteFile(filepath.Join(data, "sandbox"), []byte("live sandbox"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "profile_survival.1"), []byte("live profile"), 0644); err != nil {
		t.Fatal(err)
	}
	return id, backups, data, sandboxPath
}

func doEditPost(t *testing.T, id, body string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/edit/"+id, strings.NewReader(body))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	DoEditHandler(w, req)
	return w
}

// snapshotDirs returns backup folders other than the edited one.
func snapshotDirs(t *testing.T, backups, except string) []string {
	t.Helper()
	entries, err := os.ReadDir(backups)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != except {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestEditAppliesToLiveSave(t *testing.T) {
	id, backups, data, sandboxPath := editFixture(t)
	origBackup, err := os.ReadFile(sandboxPath)
	if err != nil {
		t.Fatal(err)
	}

	w := doEditPost(t, id, `{"condition":100,"calories":2500,"afflictions":{"blood_loss":false}}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var res restoreResult
	if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("result not ok: %+v", res)
	}

	// Live save got the edited sandbox.
	live, err := os.ReadFile(filepath.Join(data, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	if c1, c2 := condOf(t, live); c1 != 100 || c2 != 100 {
		t.Fatalf("live condition = (%v, %v), want (100, 100)", c1, c2)
	}
	_, global := parseEdited(t, live)
	if v := num(t, subEntry(t, global, "m_Hunger_Serialized"), "m_CurrentReserveCaloriesProxy"); v != 2500 {
		t.Fatalf("live calories = %v, want 2500", v)
	}

	// The backup copy was edited as well.
	backupSandbox, err := os.ReadFile(filepath.Join(backups, id, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	if string(backupSandbox) != string(live) {
		t.Fatal("live sandbox differs from edited backup sandbox")
	}

	// Cached metadata is dropped.
	if _, err := os.Stat(filepath.Join(backups, id, "info.json")); !os.IsNotExist(err) {
		t.Fatal("info.json should be removed after edit")
	}

	// Two snapshots are created in the hidden _internal folder: the previous
	// live files and the pristine copy of the selected backup.
	snapRoot := filepath.Join(backups, "_internal")
	snaps := snapshotDirs(t, snapRoot, "")
	if len(snaps) != 2 {
		t.Fatalf("expected two snapshot folders (live + preserved backup), got %v", snaps)
	}
	liveSnap, preservedSnap := "", ""
	for _, s := range snaps {
		if _, err := os.Stat(filepath.Join(snapRoot, s, "profile_survival.1")); err == nil {
			liveSnap = s
			continue
		}
		preservedSnap = s
	}
	if liveSnap == "" || preservedSnap == "" {
		t.Fatalf("missing snapshot folders: %v", snaps)
	}
	snapSandbox, err := os.ReadFile(filepath.Join(snapRoot, liveSnap, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	if string(snapSandbox) != "live sandbox" {
		t.Fatalf("snapshot sandbox = %q, want old live content", snapSandbox)
	}
	snapProfile, err := os.ReadFile(filepath.Join(snapRoot, liveSnap, "profile_survival.1"))
	if err != nil {
		t.Fatal(err)
	}
	if string(snapProfile) != "live profile" {
		t.Fatalf("snapshot profile = %q, want old live content", snapProfile)
	}
	preservedSandbox, err := os.ReadFile(filepath.Join(snapRoot, preservedSnap, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	if string(preservedSandbox) != string(origBackup) {
		t.Fatal("preserved backup does not match the pre-edit backup")
	}
}

func TestEditAfflictionToggle(t *testing.T) {
	id, _, data, _ := editFixture(t)

	// Clear infection risk, then enable it again.
	w := doEditPost(t, id, `{"afflictions":{"infection_risk":false}}`, nil)
	var res restoreResult
	if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("clear: %+v", res)
	}

	live, err := os.ReadFile(filepath.Join(data, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	active, err := activeAfflictions(live)
	if err != nil {
		t.Fatal(err)
	}
	if active["infection_risk"] {
		t.Fatal("infection_risk should be inactive")
	}

	w = doEditPost(t, id, `{"afflictions":{"infection_risk":true}}`, nil)
	if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("enable: %+v", res)
	}
	live, err = os.ReadFile(filepath.Join(data, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	active, err = activeAfflictions(live)
	if err != nil {
		t.Fatal(err)
	}
	if !active["infection_risk"] {
		t.Fatal("infection_risk should be active again")
	}
}

func TestEditValidation(t *testing.T) {
	id, backups, data, _ := editFixture(t)

	cases := []string{
		`{"condition":101}`,
		`{"calories":-1}`,
		`{"thirst":150}`,
		`{"afflictions":{"not_a_real_affliction":true}}`,
		`{}`,
		`not json`,
	}
	for _, body := range cases {
		w := doEditPost(t, id, body, nil)
		var res restoreResult
		if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if res.OK || res.Error == "" {
			t.Fatalf("%s: expected error, got %+v", body, res)
		}
	}

	if snaps := snapshotDirs(t, filepath.Join(backups, "_internal"), ""); len(snaps) != 0 {
		t.Fatalf("no snapshot should be created on validation error, got %v", snaps)
	}
	if got, _ := os.ReadFile(filepath.Join(data, "sandbox")); string(got) != "live sandbox" {
		t.Fatal("live save must not change on validation error")
	}
}

func TestEditRejectsSameFolders(t *testing.T) {
	id, backups, _, _ := editFixture(t)
	// Point the game saves folder at the backup root: an edit must refuse
	// instead of patching the snapshot it just made.
	DataFolder = backups

	w := doEditPost(t, id, `{"condition":100}`, nil)
	var res restoreResult
	if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Error == "" {
		t.Fatalf("expected error when folders match, got %+v", res)
	}
}

func TestEditRequiresPost(t *testing.T) {
	id, _, data, _ := editFixture(t)

	req := httptest.NewRequest(http.MethodGet, "/edit/"+id, nil)
	w := httptest.NewRecorder()
	DoEditHandler(w, req)

	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusFound)
	}
	if got, _ := os.ReadFile(filepath.Join(data, "sandbox")); string(got) != "live sandbox" {
		t.Fatal("GET request must not modify the save")
	}
}

func TestEditRejectsCrossOrigin(t *testing.T) {
	id, _, data, _ := editFixture(t)

	w := doEditPost(t, id, `{"condition":100}`, map[string]string{"Origin": "http://evil.example"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
	}
	if got, _ := os.ReadFile(filepath.Join(data, "sandbox")); string(got) != "live sandbox" {
		t.Fatal("cross-origin request must not modify the save")
	}
}

// TestEditRealSave is an opt-in integration check against a real game save:
//
//	LDB_TEST_SAVE=/path/to/sandbox go test ./app/ -run TestEditRealSave -v
func TestEditRealSave(t *testing.T) {
	src := os.Getenv("LDB_TEST_SAVE")
	if src == "" {
		t.Skip("set LDB_TEST_SAVE to a real sandbox file to run this check")
	}

	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}

	e := SaveEdit{
		Condition:   ptr(100),
		Calories:    ptr(2500),
		Thirst:      ptr(100),
		Fatigue:     ptr(100),
		Freezing:    ptr(100),
		Afflictions: map[string]bool{},
	}
	for _, d := range afflictionDefs {
		e.Afflictions[d.Key] = false
	}
	edited, err := editSaveBytes(raw, e)
	if err != nil {
		t.Fatal(err)
	}

	if c1, c2 := condOf(t, edited); c1 != 100 || c2 != 100 {
		t.Fatalf("condition = (%v, %v), want (100, 100)", c1, c2)
	}
	active, err := activeAfflictions(edited)
	if err != nil {
		t.Fatal(err)
	}
	for k, on := range active {
		if on {
			t.Errorf("affliction %s still active", k)
		}
	}

	// The edited file must be readable by the existing cache parsers.
	backups := t.TempDir()
	SetBackupFolder(backups)
	id := "test-save"
	dir := filepath.Join(backups, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sandbox"), edited, 0644); err != nil {
		t.Fatal(err)
	}

	gd := loadGlobalData(id)
	t.Logf("after edit — hunger: %q, thirst: %q, fatigue: %q, freezing: %q, afflictions: %v",
		gd.Hunger, gd.Thirst, gd.Fatigue, gd.Freezing, gd.Afflictions)
	if !gd.HasCalories || gd.CaloriesValue != 2500 {
		t.Fatalf("calories = %v (has=%v), want 2500", gd.CaloriesValue, gd.HasCalories)
	}
	for k, on := range gd.ActiveAffliction {
		if on {
			t.Errorf("affliction %s still active after load", k)
		}
	}

	item, _, err := loadData(id)
	if err != nil {
		t.Fatalf("loadData on edited save: %v", err)
	}
	t.Logf("after edit — condition: %s, region: %s, survived: %s", item.Condition, item.Region, item.HoursSurvived)
	if item.Condition != "100.00" {
		t.Errorf("loaded condition = %s, want 100.00", item.Condition)
	}

	// Full EditSave flow in temp dirs with the real file: snapshot, edit, apply.
	backups2 := t.TempDir()
	data2 := t.TempDir()
	SetBackupFolder(backups2)
	DataFolder = data2

	if err := os.WriteFile(filepath.Join(data2, "sandbox40"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data2, "profile_survival.1"), []byte("profile"), 0644); err != nil {
		t.Fatal(err)
	}
	id2 := "real-test"
	dir2 := filepath.Join(backups2, id2)
	if err := os.MkdirAll(dir2, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, "sandbox40"), raw, 0644); err != nil {
		t.Fatal(err)
	}

	if err := EditSave(id2, e); err != nil {
		t.Fatalf("EditSave on real file: %v", err)
	}

	snapRoot2 := filepath.Join(backups2, "_internal")
	snaps := snapshotDirs(t, snapRoot2, "")
	var liveSnap2 string
	for _, s := range snaps {
		if _, err := os.Stat(filepath.Join(snapRoot2, s, "profile_survival.1")); err == nil {
			liveSnap2 = s
			break
		}
	}
	if liveSnap2 == "" {
		t.Fatalf("no live snapshot found in %v", snaps)
	}
	if got, err := os.ReadFile(filepath.Join(snapRoot2, liveSnap2, "sandbox40")); err != nil || string(got) != string(raw) {
		t.Fatal("snapshot must contain the original live file bytes")
	}
	if got, err := os.ReadFile(filepath.Join(snapRoot2, liveSnap2, "profile_survival.1")); err != nil || string(got) != "profile" {
		t.Fatal("snapshot must contain the original profile file")
	}

	live, err := os.ReadFile(filepath.Join(data2, "sandbox40"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(backups2, id2, "sandbox40")); err != nil || string(got) != string(live) {
		t.Fatal("live sandbox differs from edited backup sandbox")
	}
	if c1, _ := condOf(t, live); c1 != 100 {
		t.Fatalf("live condition = %v, want 100", c1)
	}
}

// TestEditDayAndHour sets the in-game day and hour and checks that every
// related counter follows.
func TestEditDayAndHour(t *testing.T) {
	day := 42
	hour := 18.0
	edited, err := editSaveBytes(saveWithTime(t), SaveEdit{Day: &day, Hour: &hour})
	if err != nil {
		t.Fatal(err)
	}
	_, global := parseEdited(t, edited)

	tod := subEntry(t, global, "m_TimeOfDay_Serialized")
	if v, _ := tod["m_UniStormDayNumberProxy"].(float64); v != 42 {
		t.Fatalf("day number = %v, want 42", v)
	}
	if v, _ := tod["m_UniStormDayCounterProxy"].(float64); v != 42 {
		t.Fatalf("day counter = %v, want 42", v)
	}
	if v, _ := tod["m_TimeProxy"].(float64); v != 0.75 {
		t.Fatalf("time proxy = %v, want 0.75 (18:00)", v)
	}
	if v, _ := subEntry(t, global, "m_RestSerialized")["m_LastDisplayedDayNumberOnAwake"].(float64); v != 42 {
		t.Fatalf("rest day = %v, want 42", v)
	}
	logm := subEntry(t, global, "m_LogSerialized")
	if v, _ := logm["m_DayToLogEndOfDayInfo"].(float64); v != 42 {
		t.Fatalf("log end-of-day = %v, want 42", v)
	}
	// Journal entries shift with the day so the calendar stays consistent.
	list, _ := logm["m_LogDayInfoList"].([]interface{})
	if len(list) != 2 {
		t.Fatalf("log entries = %d, want 2", len(list))
	}
	for i, want := range []float64{36, 42} {
		m, _ := list[i].(map[string]interface{})
		if v, _ := m["m_DayNumber"].(float64); v != want {
			t.Errorf("log entry %d = %v, want %v", i, v, want)
		}
	}
}

// TestEditHourOnlyKeepsDay changes only the time of day.
func TestEditHourOnlyKeepsDay(t *testing.T) {
	hour := 6.0
	edited, err := editSaveBytes(saveWithTime(t), SaveEdit{Hour: &hour})
	if err != nil {
		t.Fatal(err)
	}
	_, global := parseEdited(t, edited)
	tod := subEntry(t, global, "m_TimeOfDay_Serialized")
	if v, _ := tod["m_UniStormDayNumberProxy"].(float64); v != 7 {
		t.Fatalf("day number changed to %v, want 7", v)
	}
	if v, _ := tod["m_TimeProxy"].(float64); v != 0.25 {
		t.Fatalf("time proxy = %v, want 0.25 (06:00)", v)
	}
}

// TestEditHourRange rejects out-of-range hours through validation.
func TestEditHourRange(t *testing.T) {
	bad := 25.0
	if err := (SaveEdit{Hour: &bad}).validate(); err == nil {
		t.Fatal("expected an error for hour 25")
	}
	badDay := 0
	if err := (SaveEdit{Day: &badDay}).validate(); err == nil {
		t.Fatal("expected an error for day 0")
	}
	ok, okHour := 100, 23.5
	if err := (SaveEdit{Day: &ok, Hour: &okHour}).validate(); err != nil {
		t.Fatalf("day 100 at 23:30 should be valid: %v", err)
	}
}

// saveWithTime builds a save with time data on day 7 at noon.
func saveWithTime(t *testing.T) []byte {
	t.Helper()
	global := map[string]interface{}{
		"m_Condition_Serialized": `{"m_CurrentHPProxy":50.0}`,
		"m_TimeOfDay_Serialized": `{"m_TimeProxy":0.5,"m_UniStormDayNumberProxy":7,"m_UniStormDayCounterProxy":7,"m_UniStormMoonPhaseIndexProxy":4}`,
		"m_RestSerialized":       `{"m_LastDisplayedDayNumberOnAwake":7}`,
		"m_LogSerialized":        `{"m_DayToLogEndOfDayInfo":7,"m_LogDayInfoList":[{"m_DayNumber":1},{"m_DayNumber":7}],"m_TodayLogDayInfo":{"m_DayNumber":7}}`,
	}
	top := map[string]interface{}{
		"m_Dict": map[string]interface{}{
			"info":   mustEncodeEntry(t, []byte(`{"m_Condition":50.0}`)),
			"global": mustEncodeEntry(t, mustJSON(t, global)),
		},
	}
	return compressForTest(t, mustJSON(t, top))
}

// TestEditSaveLeavesSiblingSandbox verifies that only the edited save file is
// applied to the live folder; other sandbox slots in the backup must not be
// copied over, so they cannot be reverted to stale bytes.
func TestEditSaveLeavesSiblingSandbox(t *testing.T) {
	id, backups, data, _ := editFixture(t)

	sibling := "sandbox2"
	if err := os.WriteFile(filepath.Join(backups, id, sibling), []byte("other backup slot"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, sibling), []byte("live sibling"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := EditSave(id, SaveEdit{Condition: ptr(100)}); err != nil {
		t.Fatalf("EditSave: %v", err)
	}

	liveSibling, err := os.ReadFile(filepath.Join(data, sibling))
	if err != nil {
		t.Fatal(err)
	}
	if string(liveSibling) != "live sibling" {
		t.Fatalf("sibling live slot was overwritten: %q", liveSibling)
	}
}

// TestDeserializeHandlesUnityTokens verifies that the shared save reader parses
// Unity's Infinity/NaN number tokens, matching the lenient affliction checker.
func TestDeserializeHandlesUnityTokens(t *testing.T) {
	g := map[string]interface{}{
		"m_Entry": `{"m_ElapsedHours":Infinity,"m_Locations":[1],"m_Ratio":NaN}`,
	}
	m := deserialize(g, "m_Entry")
	if m == nil {
		t.Fatal("deserialize rejected Unity Infinity/NaN tokens")
	}
	if locs, _ := m["m_Locations"].([]interface{}); len(locs) != 1 {
		t.Fatalf("m_Locations = %v, want one entry", m["m_Locations"])
	}
}

// TestEditSaveBytesRejectsMissingGlobal verifies that a requested edit whose
// target block is missing returns an error instead of silently succeeding.
func TestEditSaveBytesRejectsMissingGlobal(t *testing.T) {
	top := map[string]interface{}{
		"m_Dict": map[string]interface{}{
			"info": mustEncodeEntry(t, []byte(`{"m_Condition":12}`)),
		},
	}
	raw := compressForTest(t, mustJSON(t, top))
	if _, err := editSaveBytes(raw, SaveEdit{Condition: ptr(100)}); err == nil {
		t.Fatal("expected an error when the save has no global block")
	}
}

// TestEditSaveBytesRejectsMissingInfo verifies the same for condition edits
// when the info block is missing.
func TestEditSaveBytesRejectsMissingInfo(t *testing.T) {
	top := map[string]interface{}{
		"m_Dict": map[string]interface{}{
			"global": mustEncodeEntry(t, []byte(`{"m_Condition_Serialized":"{\"m_CurrentHPProxy\":12}"}`)),
		},
	}
	raw := compressForTest(t, mustJSON(t, top))
	if _, err := editSaveBytes(raw, SaveEdit{Condition: ptr(100)}); err == nil {
		t.Fatal("expected an error when the save has no info block")
	}
}

func TestEditWellFed(t *testing.T) {
	on := true
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{WellFed: &on})
	if err != nil {
		t.Fatal(err)
	}
	_, global := parseEdited(t, edited)
	wf := subEntry(t, global, "m_WellFedSerialized")
	if v, _ := wf["m_ElapsedHoursNotStarving"].(float64); v < 72 {
		t.Fatalf("well fed hours = %v, want >= 72", wf["m_ElapsedHoursNotStarving"])
	}

	off := false
	edited2, err := editSaveBytes(invSaveFixture(t), SaveEdit{WellFed: &off})
	if err != nil {
		t.Fatal(err)
	}
	_, global2 := parseEdited(t, edited2)
	wf2 := subEntry(t, global2, "m_WellFedSerialized")
	if v, _ := wf2["m_ElapsedHoursNotStarving"].(float64); v != 0 {
		t.Fatalf("well fed hours = %v, want 0", wf2["m_ElapsedHoursNotStarving"])
	}
}

func TestEditBuffs(t *testing.T) {
	w, c, r := 0.5, 0.3, 2.0
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{Warming: &w, Coffee: &c, Rest: &r})
	if err != nil {
		t.Fatal(err)
	}
	_, global := parseEdited(t, edited)
	pm := subEntry(t, global, "m_PlayerManagerSerialized")
	for field, want := range map[string]float64{
		"m_FreezingBuffHoursRemaining":      0.5,
		"m_FatigueBuffHoursRemaining":       0.3,
		"m_ConditionRestBuffHoursRemaining": 2,
		"m_FreezingRateScale":               0.5,
		"m_FatigueRateScale":                0.5,
	} {
		if v, _ := pm[field].(float64); v != want {
			t.Fatalf("%s = %v, want %v", field, pm[field], want)
		}
	}
}

func TestEditWeather(t *testing.T) {
	stage := "Blizzard"
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{Weather: &stage})
	if err != nil {
		t.Fatal(err)
	}
	_, global := parseEdited(t, edited)
	w := subEntry(t, global, "m_Weather_Serialized")
	if v, _ := w["m_WeatherStageProxy"].(string); v != "Blizzard" {
		t.Fatalf("weather stage = %q, want Blizzard", w["m_WeatherStageProxy"])
	}
	tr := subEntry(t, global, "m_WeatherTransition_Serialized")
	if v, _ := tr["m_CurrentWeatherSetName"].(string); v != "Blizzard" {
		t.Fatalf("weather set = %q, want Blizzard", tr["m_CurrentWeatherSetName"])
	}
	if v, _ := tr["m_CurrentWeatherSetType"].(float64); v != 7 {
		t.Fatalf("weather type = %v, want 7", tr["m_CurrentWeatherSetType"])
	}
}

func TestEditSubObjectSafety(t *testing.T) {
	g := map[string]interface{}{}
	if err := editSubObject(g, "m_Test", func(m map[string]interface{}) { m["x"] = 1.0 }); err != nil {
		t.Fatalf("create on missing: %v", err)
	}
	if g["m_Test"] == nil {
		t.Fatal("missing sub-object was not created")
	}

	bad := map[string]interface{}{"m_Test": "not json"}
	if err := editSubObject(bad, "m_Test", func(m map[string]interface{}) { m["x"] = 1.0 }); err == nil {
		t.Fatal("expected an error for an unparseable sub-object")
	}
	if bad["m_Test"] != "not json" {
		t.Fatal("unparseable sub-object must not be overwritten")
	}
}
