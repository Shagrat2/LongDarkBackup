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
	units := 5.0
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{
		AddItems: []string{"GEAR_Coal", "GEAR_CandyBar"},
		AddUnits: &units,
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
	units := 2.0
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{AddItems: prefabs, AddUnits: &units})
	if err != nil {
		t.Fatalf("adding every catalog item failed: %v", err)
	}
	inv := invOf(t, edited)
	if len(inv.Items()) != 3+len(prefabs) {
		t.Fatalf("items = %d, want %d", len(inv.Items()), 3+len(prefabs))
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
	cases := []struct{ gear, key, field string }{
		{`{"m_WaterSupplySerialized":"{\"m_VolumeProxy\":1206899968}"}`, "m_WaterSupplySerialized", "m_VolumeProxy"},
		{`{"m_LiquidItemSerialized":"{\"m_LiquidLitersProxy\":5e8}"}`, "m_LiquidItemSerialized", "m_LiquidLitersProxy"},
		{`{"m_KeroseneLampItemSerialized":"{}"}`, "m_KeroseneLampItemSerialized", "m_CurrentFuelLitersProxy"},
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
		if v, _ := sub[c.field].(float64); v != 1.75 {
			t.Fatalf("%s: %s = %v, want 1.75", c.key, c.field, sub[c.field])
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

// TestAddMeatByWeight adds venison by kilograms and checks mass and calories.
func TestAddMeatByWeight(t *testing.T) {
	kg := 2.5
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{
		AddItems:   []string{"GEAR_CookedMeatDeer"},
		AddAmounts: []float64{kg},
	})
	if err != nil {
		t.Fatal(err)
	}
	items := invOf(t, edited).Items()
	last := items[len(items)-1]
	if last.Prefab != "GEAR_CookedMeatDeer" {
		t.Fatalf("last = %+v", last)
	}
	if last.Unit != unitsKg || last.Units != 2.5 {
		t.Fatalf("meat amount = (%v,%v), want (2.5, kg)", last.Units, last.Unit)
	}
	if got, want := formatAmount(last.Units, last.Unit), "2.50 "+T(MsgUnitKg); got != want {
		t.Fatalf("formatted = %q, want %q", got, want)
	}

	// The stored gear carries a matching weight and 960 kcal per kg.
	inv := invOf(t, edited)
	gear := inv.gear[len(inv.gear)-1]
	if w, _ := gear["m_WeightKG"].(float64); w != 2.5e9 {
		t.Fatalf("stored weight = %v, want 2.5e9 (2.5 kg in nanograms)", w)
	}
	food := deserialize(gear, "m_FoodItemSerialized")
	if v, _ := food["m_CaloriesTotal"].(float64); v != 2400 {
		t.Fatalf("calories = %v, want 2400 (2.5 kg * 960)", v)
	}
}

// TestMeatDefaultWeight adds meat without an amount and gets one kilogram.
func TestMeatDefaultWeight(t *testing.T) {
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{AddItems: []string{"GEAR_CuredMeat"}})
	if err != nil {
		t.Fatal(err)
	}
	items := invOf(t, edited).Items()
	last := items[len(items)-1]
	if last.Unit != unitsKg {
		t.Fatalf("unit = %v, want kg", last.Unit)
	}
	if last.Units != 1 {
		t.Fatalf("default amount = %v, want 1 kg", last.Units)
	}
}

// TestPackagedFoodIsSingle confirms packaged food still counts as one piece.
func TestPackagedFoodIsSingle(t *testing.T) {
	edited, err := editSaveBytes(invSaveFixture(t), SaveEdit{AddItems: []string{"GEAR_CandyBar"}})
	if err != nil {
		t.Fatal(err)
	}
	inv := invOf(t, edited)
	gear := inv.gear[len(inv.gear)-1]
	food := deserialize(gear, "m_FoodItemSerialized")
	if v, _ := food["m_CaloriesTotal"].(float64); v != 250 {
		t.Fatalf("candy bar calories = %v, want 250", v)
	}
	if _, has := gear["m_WeightKG"]; has {
		t.Fatal("packaged food should not get a weight override")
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
		{itemDef{Prefab: "GEAR_CandyBar", Kind: kindFood}, "calories"},
		{itemDef{Prefab: "GEAR_CookedMeatDeer", Kind: kindFood}, "kg"},
	}
	for _, c := range cases {
		if got := catalogUnits(c.def); got != c.want {
			t.Errorf("%s: catalogUnits = %q, want %q", c.def.Prefab, got, c.want)
		}
	}
}
