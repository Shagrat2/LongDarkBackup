package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// invSaveFixture builds an LZF-compressed save whose inventory has three items.
func invSaveFixture(t *testing.T) []byte {
	t.Helper()
	return compressForTest(t, invSaveFixtureJSON(t))
}

// invSaveFixtureJSON builds the decompressed JSON of the same save.
func invSaveFixtureJSON(t *testing.T) []byte {
	t.Helper()

	mkItem := func(prefab string, extra string) map[string]interface{} {
		gear := `{"m_HoursPlayed":100.0,"m_Position":[10,20,30],"m_Rotation":[0.0,0.0,0.0,1.0],` +
			`"m_InstanceIDProxy":` + extra + `,"m_CurrentHPProxy":75.0,"m_NormalizedCondition":0.75,` +
			`"m_BeenInPlayerInventoryProxy":true,"m_BeenInspectedProxy":true,"m_HasBeenOwnedByPlayer":true,` +
			`"m_GearItemSaveVersion":5,"m_InspectSerialized":"{}"}`
		return map[string]interface{}{"m_PrefabName": prefab, "m_SerializedGear": gear}
	}

	inv := map[string]interface{}{
		"m_SerializedItems": []interface{}{
			mkItem("GEAR_Knife", "111"),
			mkItem("GEAR_Arrow", "222"),
			mkItem("GEAR_CandyBar", "333"),
		},
		"m_QuickSelectInstanceIDs": []interface{}{float64(0), float64(0), float64(0), float64(0)},
	}
	invJSON, err := json.Marshal(inv)
	if err != nil {
		t.Fatal(err)
	}

	global := map[string]interface{}{
		"m_Condition_Serialized":    `{"m_CurrentHPProxy":50.0}`,
		"m_PlayerManagerSerialized": `{"m_SaveGamePosition":[2479.19,121.81,1349.77]}`,
		"m_TimeOfDay_Serialized":    `{"m_HoursPlayedNotPausedProxy":123.5}`,
		"m_Inventory_Serialized":    string(invJSON),
	}
	top := map[string]interface{}{
		"m_Dict": map[string]interface{}{
			"info":   mustEncodeEntry(t, []byte(`{"m_Condition":50.0}`)),
			"global": mustEncodeEntry(t, mustJSON(t, global)),
		},
	}
	return mustJSON(t, top)
}

func mustJSON(t *testing.T, v interface{}) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// invOf decodes the inventory from an edited save.
func invOf(t *testing.T, edited []byte) *Inventory {
	t.Helper()
	_, global := parseEdited(t, edited)
	s, _ := global["m_Inventory_Serialized"].(string)
	inv, err := parseInventory(s)
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestParseInventoryItems(t *testing.T) {
	inv := invOf(t, invSaveFixture(t))
	items := inv.Items()
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3", len(items))
	}
	if items[0].Prefab != "GEAR_Knife" || items[0].Condition != 75 {
		t.Fatalf("item 0 = %+v", items[0])
	}
	if items[2].Label != "Candy Bar" {
		t.Fatalf("label = %q, want %q", items[2].Label, "Candy Bar")
	}
}

func TestEditRemoveItems(t *testing.T) {
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{RemoveItems: []int{0, 2}})
	if err != nil {
		t.Fatal(err)
	}
	inv := invOf(t, edited)
	items := inv.Items()
	if len(items) != 1 || items[0].Prefab != "GEAR_Arrow" {
		t.Fatalf("after removal items = %+v", items)
	}
}

func TestEditRemoveRejectsBadIndex(t *testing.T) {
	_, err := editSaveBytes(invSaveFixture(t), SaveEdit{RemoveItems: []int{5}})
	if err == nil {
		t.Fatal("expected error for out-of-range index")
	}
}

func TestEditAddItems(t *testing.T) {
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{
		AddItems:   []string{"GEAR_Coal", "GEAR_CandyBar"},
		AddAmounts: []float64{5, 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	inv := invOf(t, edited)
	items := inv.Items()
	if len(items) != 5 {
		t.Fatalf("items = %d, want 5", len(items))
	}

	// Added coal is a stack of 5.
	if items[3].Prefab != "GEAR_Coal" || items[3].Units != 5 {
		t.Fatalf("added coal = %+v", items[3])
	}

	// Added item sits at the player position with a fresh instance id.
	g := inv.gear[3]
	pos, _ := g["m_Position"].([]interface{})
	if len(pos) != 3 || pos[0].(float64) != 2479.19 {
		t.Fatalf("added item position = %v", g["m_Position"])
	}
	ids := map[float64]bool{}
	for _, gg := range inv.gear {
		id, _ := gg["m_InstanceIDProxy"].(float64)
		if ids[id] {
			t.Fatalf("duplicate instance id %v", id)
		}
		ids[id] = true
	}

	// Food keeps amount-1 semantics and gets calories.
	food := inv.gear[4]
	if food["m_CurrentHPProxy"].(float64) != 100 {
		t.Fatalf("new food condition = %v", food["m_CurrentHPProxy"])
	}
	sub := deserialize(food, "m_FoodItemSerialized")
	if sub == nil || sub["m_CaloriesTotal"].(float64) != 250 {
		t.Fatalf("food calories = %v", sub)
	}

	// Untouched inventory keys survive.
	if _, ok := inv.other["m_QuickSelectInstanceIDs"]; !ok {
		t.Fatal("m_QuickSelectInstanceIDs was dropped")
	}
}

func TestEditAddRejectsUnknownItem(t *testing.T) {
	_, err := editSaveBytes(invSaveFixture(t), SaveEdit{AddItems: []string{"GEAR_DoesNotExist"}})
	if err == nil {
		t.Fatal("expected error for unknown prefab")
	}
}

func TestEditInventoryUnchangedIsByteIdentical(t *testing.T) {
	// Editing only the condition must leave the inventory string untouched.
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{Condition: ptr(80)})
	if err != nil {
		t.Fatal(err)
	}
	origInv := invOf(t, invSaveFixture(t))
	newInv := invOf(t, edited)
	if origInv.raw != newInv.raw {
		t.Fatal("inventory changed although it was not edited")
	}
}

func TestEditAllKindsAdd(t *testing.T) {
	var prefabs []string
	for _, d := range inventoryCatalog {
		prefabs = append(prefabs, d.Prefab)
	}
	// One piece of every item, so each catalog entry lands exactly once.
	units := 1.0
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{AddItems: prefabs, AddUnits: &units})
	if err != nil {
		t.Fatalf("adding every catalog item failed: %v", err)
	}
	inv := invOf(t, edited)
	// Every prefab adds one piece: food is counted in pieces, not weight.
	want := 3 + len(prefabs)
	if len(inv.Items()) != want {
		t.Fatalf("items = %d, want %d", len(inv.Items()), want)
	}
	// Every added gear is valid JSON with the required fields.
	for i := 3; i < len(inv.gear); i++ {
		g := inv.gear[i]
		for _, k := range []string{"m_HoursPlayed", "m_Position", "m_Rotation", "m_InstanceIDProxy", "m_GearItemSaveVersion"} {
			if _, ok := g[k]; !ok {
				t.Fatalf("added %s misses %s", inv.entries[i]["m_PrefabName"], k)
			}
		}
	}
}

func TestEditHandlerInventory(t *testing.T) {
	backups := t.TempDir()
	data := t.TempDir()
	SetBackupFolder(backups)
	DataFolder = data

	id := "2026-01-01-00-00-00"
	dir := filepath.Join(backups, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sandbox"), invSaveFixture(t), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "sandbox"), []byte("live"), 0644); err != nil {
		t.Fatal(err)
	}

	body := `{"remove_items":[0],"add_items":["GEAR_Cloth"],"add_units":10}`
	w := doEditPost(t, id, body, nil)
	var res restoreResult
	if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("edit failed: %+v", res)
	}

	live, err := os.ReadFile(filepath.Join(data, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	items := invOf(t, live).Items()
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3", len(items))
	}
	if items[0].Prefab != "GEAR_Arrow" {
		t.Fatalf("knife was not removed, first = %+v", items[0])
	}
	if items[2].Prefab != "GEAR_Cloth" || items[2].Units != 10 {
		t.Fatalf("cloth = %+v", items[2])
	}
}

func TestEditHandlerRejectsUnknownPrefab(t *testing.T) {
	backups := t.TempDir()
	data := t.TempDir()
	SetBackupFolder(backups)
	DataFolder = data
	id := "2026-01-01-00-00-00"
	dir := filepath.Join(backups, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sandbox"), invSaveFixture(t), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "sandbox"), []byte("live"), 0644); err != nil {
		t.Fatal(err)
	}

	w := doEditPost(t, id, `{"add_items":["GEAR_Laser"]}`, nil)
	var res restoreResult
	if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Error == "" {
		t.Fatalf("expected validation error, got %+v", res)
	}
	if got, _ := os.ReadFile(filepath.Join(data, "sandbox")); string(got) != "live" {
		t.Fatal("live save must not change")
	}
	if !strings.Contains(res.Error, "GEAR_Laser") {
		t.Fatalf("error should name the prefab, got %q", res.Error)
	}
}

// TestItemAmountUnits covers the measured values that are not piece counts.
func TestItemAmountUnits(t *testing.T) {
	cases := []struct {
		gear string
		want float64
		kind unitKind
	}{
		{`{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":2.31}"}`, 2.31, unitsLiters},
		{`{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":3000000000}"}`, 3, unitsLiters},
		{`{"m_LiquidItemSerialized":"{\"m_LiquidLitersProxy\":0.25}"}`, 0.25, unitsLiters},
		{`{"m_KeroseneLampItemSerialized":"{\"m_CurrentFuelLitersProxy\":0.56}"}`, 0.56, unitsLiters},
		{`{"m_FoodItemSerialized":"{\"m_CaloriesRemainingProxy\":320.5}"}`, 320.5, unitsCalories},
		{`{"m_StackableItemSerialized":"{\"m_UnitsProxy\":7}"}`, 7, unitsCount},
		{`{"m_FlashlightItemSerialized":"{\"m_CurrentBatteryCharge\":0.8}"}`, 80, unitsPercent},
		{`{}`, 0, unitsCount},
	}
	for _, c := range cases {
		var g map[string]interface{}
		if err := json.Unmarshal([]byte(c.gear), &g); err != nil {
			t.Fatal(err)
		}
		got, kind := itemAmount(g)
		if got != c.want || kind != c.kind {
			t.Errorf("%s: got (%v,%v), want (%v,%v)", c.gear, got, kind, c.want, c.kind)
		}
	}
}

func TestFormatAmount(t *testing.T) {
	cases := []struct {
		v    float64
		kind unitKind
		want string
	}{
		{7, unitsCount, "×7"},
		{1, unitsCount, "×1"},
		{2.31, unitsLiters, "2.31 " + T(MsgLiters)},
		{0.25, unitsLiters, "250 " + T(MsgMl)},
		{0, unitsLiters, ""},
		{320, unitsCalories, "320 " + T(MsgUnitCalories)},
		{80, unitsPercent, "80%"},
	}
	for _, c := range cases {
		if got := formatAmount(c.v, c.kind); got != c.want {
			t.Errorf("formatAmount(%v,%v) = %q, want %q", c.v, c.kind, got, c.want)
		}
	}
}

// TestAddWaterLitres adds water with a fractional amount and reads it back.
func TestAddWaterLitres(t *testing.T) {
	units := 1.5
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{
		AddItems: []string{"GEAR_WaterSupplyPotable"},
		AddUnits: &units,
	})
	if err != nil {
		t.Fatal(err)
	}
	items := invOf(t, edited).Items()
	last := items[len(items)-1]
	if last.Prefab != "GEAR_WaterSupplyPotable" {
		t.Fatalf("last = %+v", last)
	}
	if last.Units != 1.5 || last.Unit != unitsLiters {
		t.Fatalf("water amount = (%v,%v), want (1.5, litres)", last.Units, last.Unit)
	}
	if got, want := formatAmount(last.Units, last.Unit), "1.50 "+T(MsgLiters); got != want {
		t.Fatalf("formatted = %q, want %q", got, want)
	}
}

// TestAddFoodGetsCalories checks that added food carries calories, not units.
func TestAddFoodGetsCalories(t *testing.T) {
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{AddItems: []string{"GEAR_CandyBar"}})
	if err != nil {
		t.Fatal(err)
	}
	items := invOf(t, edited).Items()
	last := items[len(items)-1]
	if last.Unit != unitsCalories || last.Units != 250 {
		t.Fatalf("candy bar = %+v", last)
	}
}

// TestItemVolume reports empty and implausible container volumes.
func TestItemVolume(t *testing.T) {
	cases := []struct {
		gear       string
		wantLiters float64
		wantKind   unitKind
		wantOK     bool
	}{
		{`{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":2.31}"}`, 2.31, unitsLiters, true},
		{`{"m_WaterSupplySerialized":"{}"}`, 0, unitsLiters, true},
		// Corrupted negative counter (int32 overflow): treated as empty.
		{`{"m_LiquidItemSerialized":"{\"m_LiquidLitersProxy\":-214748364800000}"}`, 0, unitsLiters, true},
		// Nanoliter scale used by newer saves: 1.2 G = 1.2 L.
		{`{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":1206899968}"}`, 1.206899968, unitsLiters, true},
		{`{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":1000000000}"}`, 1, unitsLiters, true},
		{`{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":500000000}"}`, 0.5, unitsLiters, true},
		{`{"m_StackableItemSerialized":"{\"m_UnitsProxy\":4}"}`, 0, unitsNone, false},
	}
	for _, c := range cases {
		var g map[string]interface{}
		if err := json.Unmarshal([]byte(c.gear), &g); err != nil {
			t.Fatal(err)
		}
		v, kind, ok, _ := itemVolume(g)
		if v != c.wantLiters || kind != c.wantKind || ok != c.wantOK {
			t.Errorf("%s: got (%v,%v,%v), want (%v,%v,%v)", c.gear, v, kind, ok, c.wantLiters, c.wantKind, c.wantOK)
		}
	}
}

// TestEditSetVolumeRejectsPlainItem makes sure a volume cannot be written
// onto an item that is not a container.
func TestEditSetVolumeRejectsPlainItem(t *testing.T) {
	// Index 0 in the fixture is a knife (plain object, no container object).
	if _, err := editSaveBytes(invSaveFixture(t), SaveEdit{SetVolume: map[string]float64{"0": 2.5}}); err == nil {
		t.Fatal("expected an error for a non-container item")
	}
}

func TestSetContainerVolume(t *testing.T) {
	cases := []struct {
		gear, key, field string
		want             float64
	}{
		{`{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":1206899968}"}`, "m_WaterSupplySerialized", "m_VolumeProxy", 1.75e9},
		{`{"m_LiquidItemSerialized":"{\"m_LiquidLitersProxy\":5e8}"}`, "m_LiquidItemSerialized", "m_LiquidLitersProxy", 1.75e9},
		{`{"m_KeroseneLampItemSerialized":"{}"}`, "m_KeroseneLampItemSerialized", "m_CurrentFuelLitersProxy", 1.75},
	}
	for _, c := range cases {
		var g map[string]interface{}
		if err := json.Unmarshal([]byte(c.gear), &g); err != nil {
			t.Fatal(err)
		}
		if !setContainerVolume(g, 1.75) {
			t.Fatalf("%s: reported not a container", c.key)
		}
		sub := deserialize(g, c.key)
		if v, _ := sub[c.field].(float64); v != c.want {
			t.Fatalf("%s: %s = %v, want %v", c.key, c.field, sub[c.field], c.want)
		}
	}
	// Plain items are not containers.
	var plain map[string]interface{}
	json.Unmarshal([]byte(`{"m_StackableItemSerialized":"{\"m_UnitsProxy\":2}"}`), &plain)
	if setContainerVolume(plain, 1) {
		t.Fatal("stackable item must not accept a volume")
	}
}

// TestEditSetVolumeOnWater repairs the volume end to end.
func TestEditSetVolumeOnWater(t *testing.T) {
	// Build a save whose inventory has a water bottle with a garbage volume.
	save := invSaveFixtureJSON(t)
	var top map[string]interface{}
	if err := json.Unmarshal(save, &top); err != nil {
		t.Fatal(err)
	}
	mDict := top["m_Dict"].(map[string]interface{})
	global, err := decodeDictEntry(mDict["global"].(string))
	if err != nil {
		t.Fatal(err)
	}
	inv, err := parseInventory(global["m_Inventory_Serialized"].(string))
	if err != nil {
		t.Fatal(err)
	}
	inv.entries = append(inv.entries, map[string]interface{}{
		"m_PrefabName":     "GEAR_WaterSupplyPotable",
		"m_SerializedGear": `{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":1206899968}"}`,
	})
	inv.gear = append(inv.gear, map[string]interface{}{
		"m_WaterSupplySerialized": `{"m_VolumeProxy":1206899968}`,
	})
	inv.modified = true
	invJSON, err := inv.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	global["m_Inventory_Serialized"] = invJSON
	enc, err := encodeDictEntry(mustJSON(t, global))
	if err != nil {
		t.Fatal(err)
	}
	mDict["global"] = enc
	raw := compressForTest(t, mustJSON(t, top))

	idx := len(inv.entries) - 1
	edited, err := editSaveBytes(raw, SaveEdit{SetVolume: map[string]float64{fmt.Sprint(idx): 1.5}})
	if err != nil {
		t.Fatal(err)
	}
	items := invOf(t, edited).Items()
	last := items[len(items)-1]
	if last.Prefab != "GEAR_WaterSupplyPotable" {
		t.Fatalf("last item = %+v", last)
	}
	if !last.VolumeOK || last.Volume != 1.5 {
		t.Fatalf("volume = %v (ok=%v), want 1.5 litres", last.Volume, last.VolumeOK)
	}
	if got, want := formatVolume(last), "1.50 "+T(MsgLiters); got != want {
		t.Fatalf("formatted = %q, want %q", got, want)
	}
}

// addedGear returns the gear entries the edit appended after n0 items.
func addedGear(t *testing.T, raw []byte, n0 int) []map[string]interface{} {
	t.Helper()
	inv := invOf(t, raw)
	if len(inv.gear) < n0 {
		t.Fatalf("inventory shrank: %d < %d entries", len(inv.gear), n0)
	}
	return inv.gear[n0:]
}

// foodFacts reads the weight and total calories of a food gear entry.
func foodFacts(gear map[string]interface{}) (kg, cal float64) {
	w, _ := gear["m_WeightKG"].(float64)
	food := deserialize(gear, "m_FoodItemSerialized")
	c, _ := food["m_CaloriesTotal"].(float64)
	return normalizeWeight(w), c
}

// TestAddFoodInPieces adds every kind of food by piece count and checks that
// each piece keeps the game's own weight and calories.
func TestAddFoodInPieces(t *testing.T) {
	cases := []struct {
		prefab string
		pieces int
		kg     float64
		cal    float64
	}{
		{"GEAR_CuredMeat", 3, 0.25, 900},
		{"GEAR_CookedMeatDeer", 12, 0.25, 1000},
		{"GEAR_CookedMeatRabbit", 2, 1, 450},
		{"GEAR_BeefJerky", 5, 0.1, 350},
		{"GEAR_GranolaBar", 4, 0.1, 300},
		{"GEAR_CannedBeans", 2, 0, 600},
	}
	for _, c := range cases {
		edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{
			AddItems:   []string{c.prefab},
			AddAmounts: []float64{float64(c.pieces)},
		})
		if err != nil {
			t.Fatalf("%s: %v", c.prefab, err)
		}
		inv := invOf(t, edited)
		var added []map[string]interface{}
		for i, e := range inv.entries {
			if e["m_PrefabName"] == c.prefab {
				added = append(added, inv.gear[i])
			}
		}
		if len(added) != c.pieces {
			t.Fatalf("%s: %d entries, want %d pieces", c.prefab, len(added), c.pieces)
		}
		for _, gear := range added {
			kg, cal := foodFacts(gear)
			if kg != c.kg || cal != c.cal {
				t.Fatalf("%s: piece = %v kg, %v kcal; want %v kg, %v kcal", c.prefab, kg, cal, c.kg, c.cal)
			}
		}
		last := inv.Items()[len(inv.Items())-1]
		if last.Unit != unitsCalories || last.Units != c.cal {
			t.Fatalf("%s: shown as %+v, want %v kcal", c.prefab, last, c.cal)
		}
	}
}

// TestAddFoodRejectsFraction ensures a piece count must be whole.
func TestAddFoodRejectsFraction(t *testing.T) {
	_, err := editSaveBytes(invSaveFixture(t), SaveEdit{
		AddItems:   []string{"GEAR_CuredMeat"},
		AddAmounts: []float64{1.5},
	})
	if err == nil {
		t.Fatal("expected an error for 1.5 pieces")
	}
}

// TestAddedFoodRepeatedAddsMerge checks that asking for the same food several
// times in one request lands as that many pieces.
func TestAddedFoodRepeatedAddsMerge(t *testing.T) {
	n0 := len(invOf(t, invSaveFixture(t)).gear)
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{
		AddItems:   []string{"GEAR_BeefJerky", "GEAR_BeefJerky", "GEAR_BeefJerky"},
		AddAmounts: []float64{1, 2, 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(addedGear(t, edited, n0)); got != 6 {
		t.Fatalf("jerky pieces = %d, want 6", got)
	}
}

// TestEditRemoveAndSetVolumeUsesOriginalIndex ensures a volume fix still
// targets the right container when the same request also removes an earlier
// entry.
func TestEditRemoveAndSetVolumeUsesOriginalIndex(t *testing.T) {
	inv := map[string]interface{}{
		"m_SerializedItems": []interface{}{
			map[string]interface{}{"m_PrefabName": "GEAR_Arrow", "m_SerializedGear": `{"m_StackableItemSerialized":"{\"m_UnitsProxy\":3}"}`},
			map[string]interface{}{"m_PrefabName": "GEAR_WaterSupplyPotable", "m_SerializedGear": `{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":1206899968}"}`},
			map[string]interface{}{"m_PrefabName": "GEAR_Cloth", "m_SerializedGear": `{}`},
		},
	}
	b, err := json.Marshal(inv)
	if err != nil {
		t.Fatal(err)
	}
	g := map[string]interface{}{"m_Inventory_Serialized": string(b)}

	// Remove index 0 and repair the water container at original index 1.
	if err := applyInventoryEdit(g, SaveEdit{
		RemoveItems: []int{0},
		SetVolume:   map[string]float64{"1": 1.5},
	}); err != nil {
		t.Fatal(err)
	}

	parsed, err := parseInventory(g["m_Inventory_Serialized"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.entries) != 2 {
		t.Fatalf("items = %d, want 2", len(parsed.entries))
	}
	items := parsed.Items()
	if items[0].Prefab != "GEAR_WaterSupplyPotable" {
		t.Fatalf("first = %+v, want water", items[0])
	}
	if !items[0].VolumeOK || items[0].Volume != 1.5 {
		t.Fatalf("water volume = %v (ok=%v), want 1.5", items[0].Volume, items[0].VolumeOK)
	}
	if items[1].Prefab != "GEAR_Cloth" {
		t.Fatalf("second = %+v, want cloth", items[1])
	}
}

// TestCatalogUnitsMatchesStoredAmounts makes sure the add-item quantity input
// is only enabled for kinds whose amount the backend actually stores.
func TestCatalogUnitsMatchesStoredAmounts(t *testing.T) {
	cases := []struct {
		def  itemDef
		want string
	}{
		{itemDef{Prefab: "GEAR_ClothingParka", Kind: kindClothing}, "none"},
		{itemDef{Prefab: "GEAR_Arrow", Kind: kindStack}, "pieces"},
		{itemDef{Prefab: "GEAR_WaterSupplyPotable", Kind: kindWater}, "liters"},
		{itemDef{Prefab: "GEAR_CandyBar", Kind: kindFood}, "pieces"},
		{itemDef{Prefab: "GEAR_CookedMeatDeer", Kind: kindFood}, "pieces"},
	}
	for _, c := range cases {
		if got := catalogUnits(c.def); got != c.want {
			t.Errorf("%s: catalogUnits = %q, want %q", c.def.Prefab, got, c.want)
		}
	}
}

// TestAddRifleHasWeaponState guards the fix for the invalid weapon item that
// made the game kill the character: a rifle must carry m_WeaponItemSerialized
// and a weight.
func TestAddRifleHasWeaponState(t *testing.T) {
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{AddItems: []string{"GEAR_Rifle"}})
	if err != nil {
		t.Fatal(err)
	}
	inv := invOf(t, edited)
	var gear map[string]interface{}
	for i, e := range inv.entries {
		if e["m_PrefabName"] == "GEAR_Rifle" {
			gear = inv.gear[i]
		}
	}
	if gear == nil {
		t.Fatal("rifle was not added")
	}
	if _, ok := gear["m_WeaponItemSerialized"]; !ok {
		t.Fatal("added rifle has no m_WeaponItemSerialized")
	}
	if w, _ := gear["m_WeightKG"].(float64); w <= 0 {
		t.Fatalf("added rifle weight = %v, want > 0", gear["m_WeightKG"])
	}
}

// TestAddWaterUsesNanoliters verifies added water is written in the same
// nanoliter scale real saves use.
func TestAddWaterUsesNanoliters(t *testing.T) {
	amount := 2.5
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{
		AddItems: []string{"GEAR_WaterSupplyPotable"},
		AddUnits: &amount,
	})
	if err != nil {
		t.Fatal(err)
	}
	inv := invOf(t, edited)
	var vol float64
	found := false
	for i, e := range inv.entries {
		if e["m_PrefabName"] != "GEAR_WaterSupplyPotable" {
			continue
		}
		w := deserialize(inv.gear[i], "m_WaterSupplySerialized")
		if w == nil {
			continue
		}
		if v, ok := w["m_VolumeProxy"].(float64); ok {
			vol, found = v, true // keep the last match: the newly added item
		}
	}
	if !found {
		t.Fatal("water was not added")
	}
	if vol < 2.4e9 || vol > 2.6e9 {
		t.Fatalf("added water volume = %v, want ~2.5e9 nanoliters", vol)
	}
}

func TestRepairAndDryItems(t *testing.T) {
	gear := map[string]interface{}{
		"m_CurrentHPProxy":         40.0,
		"m_NormalizedCondition":    0.5,
		"m_ClothingItemSerialized": `{"m_PercentWet":57.0}`,
	}
	gb, _ := json.Marshal(gear)
	invJSON, _ := json.Marshal(map[string]interface{}{
		"m_SerializedItems": []interface{}{
			map[string]interface{}{"m_PrefabName": "GEAR_CottonScarf", "m_SerializedGear": string(gb)},
		},
	})
	inv, err := parseInventory(string(invJSON))
	if err != nil {
		t.Fatal(err)
	}
	if !inv.repairItem(0) {
		t.Fatal("repairItem returned false")
	}
	if got := inv.gear[0]["m_CurrentHPProxy"].(float64); got != 80 {
		t.Fatalf("HP = %v, want 80 (max = hp/condition)", got)
	}
	if got := inv.gear[0]["m_NormalizedCondition"].(float64); got != 1 {
		t.Fatalf("condition = %v, want 1", got)
	}
	if !inv.dryItem(0) {
		t.Fatal("dryItem returned false")
	}
	sub := deserialize(inv.gear[0], "m_ClothingItemSerialized")
	if sub == nil || sub["m_PercentWet"].(float64) != 0 {
		t.Fatalf("wetness = %v, want 0", sub)
	}
	// Unsupported items are skipped, not errors.
	if inv.repairItem(99) {
		t.Fatal("repairItem(99) should be false")
	}
	inv.gear = append(inv.gear, map[string]interface{}{"m_CurrentHPProxy": 5.0})
	if inv.repairItem(1) {
		t.Fatal("repair without a condition fraction should be false")
	}
}

func TestRepairViaEdit(t *testing.T) {
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{RepairItems: []int{0}})
	if err != nil {
		t.Fatal(err)
	}
	inv := invOf(t, edited)
	g := inv.gear[0]
	if v, _ := g["m_NormalizedCondition"].(float64); v != 1 {
		t.Fatalf("condition = %v, want 1", g["m_NormalizedCondition"])
	}
	if v, _ := g["m_CurrentHPProxy"].(float64); v != 100 {
		t.Fatalf("HP = %v, want 100 (75/0.75)", g["m_CurrentHPProxy"])
	}
}

func TestItemWetnessAndFrozen(t *testing.T) {
	mk := func(prefab string, g map[string]interface{}) map[string]interface{} {
		b, _ := json.Marshal(g)
		return map[string]interface{}{"m_PrefabName": prefab, "m_SerializedGear": string(b)}
	}
	clothing := map[string]interface{}{
		"m_CurrentHPProxy":         75.0,
		"m_NormalizedCondition":    0.75,
		"m_ClothingItemSerialized": `{"m_PercentWet":57.0}`,
	}
	food := map[string]interface{}{
		"m_CurrentHPProxy":      75.0,
		"m_NormalizedCondition": 0.75,
		"m_FoodItemSerialized":  `{"m_PercentFrozen":6.0}`,
	}
	invJSON, _ := json.Marshal(map[string]interface{}{
		"m_SerializedItems": []interface{}{
			mk("GEAR_CottonScarf", clothing),
			mk("GEAR_PtarmiganCarcass", food),
		},
	})
	inv, err := parseInventory(string(invJSON))
	if err != nil {
		t.Fatal(err)
	}
	items := inv.Items()
	if items[0].Wetness != 57 {
		t.Fatalf("wetness = %v, want 57", items[0].Wetness)
	}
	if items[1].Frozen != 6 {
		t.Fatalf("frozen = %v, want 6", items[1].Frozen)
	}
}
