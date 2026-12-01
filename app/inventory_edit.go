package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
)

// ── Inventory editing ──

// unitKind tells how an item's amount is measured.
type unitKind int

const (
	unitsCount    unitKind = iota // pieces: ×N
	unitsLiters                   // water, fuel, liquids: L
	unitsCalories                 // food: kcal remaining / total
	unitsPercent                  // battery charge, etc.
	unitsNone                     // not a container
	unitsKg                       // meat and fish by weight
)

// InvItem is one inventory entry as shown in the editor.
type InvItem struct {
	Prefab    string   // GEAR_...
	Label     string   // short display name
	Units     float64  // stack units, liters, kg, calories or percent depending on Unit
	Unit      unitKind // how Units is measured
	Condition float64  // m_CurrentHPProxy, 0 when the game stores none

	// Water and other liquids: the amount the game stores plus whether it
	// looks valid. Volume is always shown, even when the value is nonsense,
	// so an empty or corrupted container is visible instead of blank.
	Volume     float64
	VolumeUnit unitKind // unitsLiters or unitsNone
	VolumeOK   bool
}

// Inventory is the parsed m_Inventory_Serialized structure together with the
// original text, so untouched saves are written back byte-identical.
type Inventory struct {
	raw      string
	entries  []map[string]interface{}
	gear     []map[string]interface{} // parsed m_SerializedGear per entry
	other    map[string]interface{}
	modified bool
}

// parseInventory decodes m_Inventory_Serialized.
func parseInventory(s string) (*Inventory, error) {
	if s == "" || s == "{}" || s == "[]" {
		return &Inventory{raw: s, other: map[string]interface{}{}}, nil
	}
	var top map[string]interface{}
	if err := json.Unmarshal([]byte(s), &top); err != nil {
		return nil, fmt.Errorf("parse inventory: %w", err)
	}
	inv := &Inventory{raw: s, other: top}
	items, _ := top["m_SerializedItems"].([]interface{})
	for _, it := range items {
		m, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		gm := map[string]interface{}{}
		if gs, _ := m["m_SerializedGear"].(string); gs != "" {
			if err := json.Unmarshal([]byte(gs), &gm); err != nil {
				return nil, fmt.Errorf("parse gear %v: %w", m["m_PrefabName"], err)
			}
		}
		inv.entries = append(inv.entries, m)
		inv.gear = append(inv.gear, gm)
	}
	return inv, nil
}

// Items lists the inventory content for the UI.
func (inv *Inventory) Items() []InvItem {
	out := make([]InvItem, 0, len(inv.entries))
	for i, m := range inv.entries {
		prefab, _ := m["m_PrefabName"].(string)
		it := InvItem{Prefab: prefab, Label: shortGearName(prefab)}
		it.Units, it.Unit = itemAmount(inv.gear[i])
		it.Condition, _ = inv.gear[i]["m_CurrentHPProxy"].(float64)
		it.Volume, it.VolumeUnit, it.VolumeOK, _ = itemVolume(inv.gear[i])
		out = append(out, it)
	}
	return out
}

// saneLiters normalizes a stored volume to liters, then filters garbage
// values. Some saves carry denormalized floats (e.g. 7.6e9 L) for water that
// was never initialized; a real water container holds at most a few liters.
func saneLiters(v float64) (float64, bool) {
	v = normalizeVolume(v)
	if v < 0 || v > 100 {
		return 0, false
	}
	return v, true
}

// itemVolume reports a container's volume: liters, whether the value is
// plausible, and the raw stored number for diagnostics.
func itemVolume(g map[string]interface{}) (float64, unitKind, bool, float64) {
	num := func(sub map[string]interface{}, keys ...string) (float64, bool) {
		if sub == nil {
			return 0, false
		}
		for _, k := range keys {
			if v, ok := sub[k].(float64); ok {
				return v, true
			}
		}
		return 0, false
	}

	var raw float64
	var present bool
	for _, c := range []struct {
		key  string
		keys []string
	}{
		{"m_WaterSupplySerialized", []string{"m_VolumeProxy"}},
		{"m_KeroseneLampItemSerialized", []string{"m_CurrentFuelLitersProxy"}},
		{"m_LiquidItemSerialized", []string{"m_LiquidLitersProxy"}},
	} {
		// The container may store "{}" when empty, so presence is decided by
		// the key existing at all, not by its content.
		if _, exists := g[c.key]; !exists {
			continue
		}
		present = true
		if v, ok := num(deserialize(g, c.key), c.keys...); ok {
			raw = v
		}
		break
	}
	if !present {
		return 0, unitsNone, false, 0
	}
	liters := normalizeVolume(raw)
	ok := liters >= 0 && liters <= 100
	return liters, unitsLiters, ok, raw
}

// volumeNanoThreshold separates the two volume scales found in saves.
// Older and some current items store plain liters (2.31), while newer ones
// store nanoliters (1745500032 = 1.7455 L). Values at or above one microliter
// cannot be a sane container volume, so they are treated as nanoliters.
const volumeNanoThreshold = 1000

// normalizeVolume converts a stored volume into liters regardless of scale.
// Negative values are corrupted counters (int32 overflow), reported as empty.
func normalizeVolume(raw float64) float64 {
	if raw < 0 {
		return 0
	}
	if raw >= volumeNanoThreshold {
		return raw / 1e9
	}
	return raw
}

// setContainerVolume writes a volume in liters into whichever container
// sub-object the gear has. It reports false when the item is not a container.
func setContainerVolume(g map[string]interface{}, liters float64) bool {
	switch {
	case g["m_WaterSupplySerialized"] != nil:
		setSubObject(g, "m_WaterSupplySerialized", map[string]interface{}{"m_VolumeProxy": liters})
	case g["m_KeroseneLampItemSerialized"] != nil:
		sub := deserialize(g, "m_KeroseneLampItemSerialized")
		if sub == nil {
			sub = map[string]interface{}{}
		}
		sub["m_CurrentFuelLitersProxy"] = liters
		setSubObject(g, "m_KeroseneLampItemSerialized", sub)
	case g["m_LiquidItemSerialized"] != nil:
		sub := deserialize(g, "m_LiquidItemSerialized")
		if sub == nil {
			sub = map[string]interface{}{}
		}
		sub["m_LiquidLitersProxy"] = liters
		if _, ok := sub["m_LiquidQuality"]; !ok {
			sub["m_LiquidQuality"] = "NonPotable"
		}
		setSubObject(g, "m_LiquidItemSerialized", sub)
	default:
		return false
	}
	return true
}

// itemAmount reads an item's measured amount: stack count, liters, calories
// or battery charge, whichever the gear carries.
func itemAmount(g map[string]interface{}) (float64, unitKind) {
	num := func(sub map[string]interface{}, key string) (float64, bool) {
		if sub == nil {
			return 0, false
		}
		v, ok := sub[key].(float64)
		return v, ok
	}

	// Water is measured in liters.
	if w := deserialize(g, "m_WaterSupplySerialized"); w != nil {
		if v, ok := num(w, "m_VolumeProxy"); ok {
			if v2, good := saneLiters(v); good {
				return v2, unitsLiters
			}
			return 0, unitsLiters
		}
	}
	// Lamps and jerry cans carry their own fuel.
	if l := deserialize(g, "m_KeroseneLampItemSerialized"); l != nil {
		if v, ok := num(l, "m_CurrentFuelLitersProxy"); ok {
			if v2, good := saneLiters(v); good {
				return v2, unitsLiters
			}
			return 0, unitsLiters
		}
	}
	// Loose liquids (lamp fuel, peroxide, oil).
	if l := deserialize(g, "m_LiquidItemSerialized"); l != nil {
		if v, ok := num(l, "m_LiquidLitersProxy"); ok {
			if v2, good := saneLiters(v); good {
				return v2, unitsLiters
			}
			return 0, unitsLiters
		}
	}
	// Flashlights report battery charge.
	if f := deserialize(g, "m_FlashlightItemSerialized"); f != nil {
		if v, ok := num(f, "m_CurrentBatteryCharge"); ok {
			return v * 100, unitsPercent
		}
	}
	// Meat and fish are shown by weight, other food by calories.
	if f := deserialize(g, "m_FoodItemSerialized"); f != nil {
		if v, ok := num(f, "m_CaloriesRemainingProxy"); ok {
			if w, ok := g["m_WeightKG"].(float64); ok && w > 0 {
				return normalizeWeight(w), unitsKg
			}
			return v, unitsCalories
		}
	}
	if s := deserialize(g, "m_StackableItemSerialized"); s != nil {
		if v, ok := num(s, "m_UnitsProxy"); ok {
			return v, unitsCount
		}
	}
	return 0, unitsCount
}

func setSubObject(m map[string]interface{}, key string, sub map[string]interface{}) {
	b, err := json.Marshal(sub)
	if err != nil {
		return
	}
	m[key] = string(b)
}

// removeIndexes drops several entries at once.
func (inv *Inventory) removeIndexes(idx []int) {
	drop := map[int]bool{}
	for _, i := range idx {
		drop[i] = true
	}
	entries := inv.entries[:0:0]
	gears := inv.gear[:0:0]
	for i := range inv.entries {
		if drop[i] {
			continue
		}
		entries = append(entries, inv.entries[i])
		gears = append(gears, inv.gear[i])
	}
	inv.entries, inv.gear = entries, gears
	inv.modified = true
}

// gearTemplate is the per-kind skeleton of m_SerializedGear for a new item.
func buildGearItem(def itemDef, units, hours float64, pos []float64, used map[string]bool) map[string]interface{} {
	quat := []interface{}{0.0, 0.0, 0.0, 1.0}
	if pos == nil {
		pos = []float64{0, 0, 0}
	}
	m := map[string]interface{}{
		"m_HoursPlayed":                hours,
		"m_Position":                   []interface{}{pos[0], pos[1], pos[2]},
		"m_Rotation":                   quat,
		"m_InstanceIDProxy":            float64(newInstanceID(used)),
		"m_CurrentHPProxy":             100.0,
		"m_NormalizedCondition":        1.0,
		"m_BeenInPlayerInventoryProxy": true,
		"m_BeenInspectedProxy":         true,
		"m_HasBeenOwnedByPlayer":       true,
		"m_GearItemSaveVersion":        5.0,
		"m_InspectSerialized":          "{}",
	}
	switch def.Kind {
	case kindStack:
		if units < 1 {
			units = 1
		}
		setSubObject(m, "m_StackableItemSerialized", map[string]interface{}{"m_UnitsProxy": units})
	case kindFood:
		// Meat and fish are sold by weight: "units" is kilograms there, and
		// calories follow from the mass. Packaged food uses fixed calories.
		if fm, ok := foodMasses[def.Prefab]; ok {
			kg := units
			if kg <= 0 {
				kg = fm.KG
			}
			if kg > 50 {
				kg = 50
			}
			cal := kg * fm.Cal
			setSubObject(m, "m_FoodItemSerialized", map[string]interface{}{
				"m_CaloriesRemainingProxy": cal,
				"m_CaloriesTotal":          cal,
				"m_HoursPlayed":            hours,
			})
			m["m_WeightKG"] = storedWeight(kg)
			m["m_HarvestedByPlayer"] = true
		} else {
			setSubObject(m, "m_FoodItemSerialized", map[string]interface{}{
				"m_CaloriesRemainingProxy": def.Cal,
				"m_CaloriesTotal":          def.Cal,
				"m_HoursPlayed":            hours,
			})
		}
	case kindClothing:
		setSubObject(m, "m_ClothingItemSerialized", map[string]interface{}{
			"m_HoursPlayed":     hours,
			"m_HasEquippedData": false,
		})
	case kindWater:
		// New items are written in plain liters, which the reader accepts.
		setSubObject(m, "m_WaterSupplySerialized", map[string]interface{}{"m_VolumeProxy": units})
	case kindKerosene:
		// Real saves: {"m_HoursPlayed":...,"m_CurrentFuelLitersProxy":...}
		setSubObject(m, "m_KeroseneLampItemSerialized", map[string]interface{}{
			"m_HoursPlayed":            hours,
			"m_CurrentFuelLitersProxy": units,
		})
	case kindMatches:
		// Real saves: matches carry an empty object.
		setSubObject(m, "m_MatchesItemSerialized", map[string]interface{}{})
	case kindLiquid:
		// Real saves: {"m_LiquidLitersProxy":...,"m_LiquidQuality":"NonPotable"}
		setSubObject(m, "m_LiquidItemSerialized", map[string]interface{}{
			"m_LiquidLitersProxy": units,
			"m_LiquidQuality":     "NonPotable",
		})
	}
	return m
}

// newInstanceID returns an instance id not present in used.
func newInstanceID(used map[string]bool) int32 {
	for {
		// Unity instance ids are int32; keep away from 0.
		id := rand.Int31()
		if id == 0 {
			continue
		}
		if id < 0 {
			id = -id
		}
		if !used[fmt.Sprint(id)] {
			return id
		}
	}
}

// addItems appends new gear entries. units applies to stackable kinds, liters
// to water/liquid. amounts, when present, overrides units positionally per
// prefab so repeated prefabs can carry different amounts.
func (inv *Inventory) addItems(prefabs []string, units float64, hours float64, pos []float64, amounts []float64) error {
	used := map[string]bool{}
	for _, g := range inv.gear {
		if id, ok := g["m_InstanceIDProxy"].(float64); ok {
			used[fmt.Sprintf("%d", int64(id))] = true
		}
	}
	for i, p := range prefabs {
		def, ok := catalogByPrefab[p]
		if !ok {
			return fmt.Errorf(T(MsgUnknownItem), p)
		}
		// A per-item amount wins over the shared one.
		itemUnits := units
		if i < len(amounts) {
			itemUnits = amounts[i]
		}
		// Liters for water/fuel/liquids, pieces for stacks, calories for food,
		// nothing for plain objects.
		switch def.Kind {
		case kindWater, kindLiquid:
			if itemUnits <= 0 {
				itemUnits = 1.0
			}
			if itemUnits > 10 {
				itemUnits = 10
			}
		case kindKerosene:
			if itemUnits <= 0 {
				itemUnits = 1.0
			}
			if itemUnits > 2 {
				itemUnits = 2
			}
		case kindStack:
			if itemUnits < 1 {
				itemUnits = 1
			}
		case kindFood:
			// Only meat sold by weight accepts an amount.
			if _, ok := foodMasses[def.Prefab]; ok {
				if itemUnits <= 0 {
					itemUnits = 1
				}
			} else {
				itemUnits = 0
			}
		case kindMatches:
			itemUnits = 0
		}
		// Reject fractional piece counts instead of silently rounding later.
		if def.Kind == kindStack && itemUnits != float64(int64(itemUnits)) {
			return fmt.Errorf(T(MsgUnitsInteger), def.Label())
		}
		g := buildGearItem(def, itemUnits, hours, pos, used)
		if id, ok := g["m_InstanceIDProxy"].(float64); ok {
			used[fmt.Sprintf("%d", int64(id))] = true
		}
		b, err := json.Marshal(g)
		if err != nil {
			return err
		}
		inv.entries = append(inv.entries, map[string]interface{}{
			"m_PrefabName":     p,
			"m_SerializedGear": string(b),
		})
		inv.gear = append(inv.gear, g)
		inv.modified = true
	}
	return nil
}

// Serialize rebuilds m_Inventory_Serialized.
func (inv *Inventory) Serialize() (string, error) {
	if !inv.modified {
		return inv.raw, nil
	}
	items := make([]interface{}, 0, len(inv.entries))
	for i, m := range inv.entries {
		gs, err := json.Marshal(inv.gear[i])
		if err != nil {
			return "", err
		}
		out := map[string]interface{}{}
		for k, v := range m {
			out[k] = v
		}
		out["m_SerializedGear"] = string(gs)
		items = append(items, out)
	}
	top := map[string]interface{}{}
	for k, v := range inv.other {
		top[k] = v
	}
	top["m_SerializedItems"] = items
	b, err := json.Marshal(top)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
