package main

import (
	"sort"
	"strings"
)

// itemKind describes how a gear prefab is stored inside m_SerializedGear.
type itemKind int

const (
	// kindMisc is a plain item with no sub-object.
	kindMisc itemKind = iota
	// kindStack is a countable item: m_StackableItemSerialized.m_UnitsProxy.
	kindStack
	// kindFood carries m_FoodItemSerialized with calorie data.
	kindFood
	// kindClothing carries m_ClothingItemSerialized.
	kindClothing
	// kindWater carries m_WaterSupplySerialized.m_VolumeProxy (liters).
	kindWater
	// kindKerosene is a lamp / jerry can carrying m_KeroseneLampItemSerialized.
	kindKerosene
	// kindMatches carries m_MatchesItemSerialized.
	kindMatches
	// kindLiquid carries m_LiquidItemSerialized.
	kindLiquid
)

// itemDef describes one prefab that can be added to the inventory.
type itemDef struct {
	Prefab   string
	Category string // food, fire, weapons, tools, medicine, materials, clothing, keys, notes, misc
	Icon     string // preview key from itemIconData, empty when there is none
	Kind     itemKind
	Cal      float64 // calories for kindFood
}

// Label is the readable name shown in the editor.
func (d itemDef) Label() string {
	return itemLabel(d.Prefab)
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// shortGearName turns GEAR_CookedMeatDeer into "Cooked Meat Deer".
func shortGearName(prefab string) string {
	s := strings.TrimPrefix(prefab, "GEAR_")
	var out strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			out.WriteByte(' ')
		}
		out.WriteRune(r)
	}
	return out.String()
}

// categoryOrder fixes the order of category tabs in the editor.
var categoryOrder = []string{"food", "fire", "weapons", "tools", "medicine",
	"materials", "clothing", "keys", "notes", "misc"}

// stackWords marks genuinely countable items. Everything else that is not
// food, clothing or a container stays a single object.
var stackWords = []string{"arrow", "ammo", "coal", "stick", "stone", "cloth", "leather",
	"feather", "wood", "tinder", "bark", "newsprint", "paper", "scrap", "matches",
	"tablet", "gunpowder", "bullet", "casing", "charcoal", "sapling", "line", "hook"}

// kindByCategory resolves the storage kind for a catalog entry.
func kindByCategory(prefab, category string) itemKind {
	switch category {
	case "clothing":
		return kindClothing
	}
	s := strings.ToLower(prefab)
	switch {
	case strings.Contains(s, "watersupply"):
		return kindWater
	case strings.Contains(s, "lampfuel") || strings.Contains(s, "lamp") && strings.Contains(s, "fuel"):
		return kindLiquid
	case strings.Contains(s, "matches"):
		return kindMatches
	case strings.Contains(s, "lamp"):
		return kindKerosene
	}
	if containsAny(s, stackWords) {
		return kindStack
	}
	return kindMisc
}

// buildCatalog merges the generated prefab list with kinds and calorie data.
func buildCatalog() []itemDef {
	out := make([]itemDef, 0, len(catalogEntries))
	for _, e := range catalogEntries {
		d := itemDef{Prefab: e.Prefab, Category: e.Category, Icon: e.Icon, Kind: kindByCategory(e.Prefab, e.Category)}
		if cal, ok := foodCalories[e.Prefab]; ok {
			d.Kind = kindFood
			d.Cal = cal
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ci, cj := categoryRank(out[i].Category), categoryRank(out[j].Category)
		if ci != cj {
			return ci < cj
		}
		return out[i].Label() < out[j].Label()
	})
	return out
}

func categoryRank(cat string) int {
	for i, c := range categoryOrder {
		if c == cat {
			return i
		}
	}
	return len(categoryOrder)
}

// inventoryCatalog lists gear that can be added through the editor.
var inventoryCatalog = buildCatalog()

// catalogByPrefab indexes the catalog for validation and defaults.
var catalogByPrefab = func() map[string]itemDef {
	m := make(map[string]itemDef, len(inventoryCatalog))
	for _, d := range inventoryCatalog {
		m[d.Prefab] = d
	}
	return m
}()

// foodCalories holds calorie totals measured in real saves.
var foodCalories = map[string]float64{
	"GEAR_CandyBar":           250,
	"GEAR_GranolaBar":         300,
	"GEAR_EnergyBar":          500,
	"GEAR_BeefJerky":          350,
	"GEAR_Crackers":           600,
	"GEAR_KetchupChips":       300,
	"GEAR_AirlineFoodChick":   620,
	"GEAR_AirlineFoodVeg":     560,
	"GEAR_TomatoSoupCan":      300,
	"GEAR_CannedSardines":     300,
	"GEAR_PinnacleCanPeaches": 450,
	"GEAR_CannedBeans":        600,
	"GEAR_CondensedMilk":      750,
	"GEAR_DogFood":            500,
	"GEAR_MapleSyrup":         850,
	"GEAR_Soda":               250,
	"GEAR_SodaOrange":         250,
	"GEAR_SodaGrape":          250,
	"GEAR_SodaEnergy":         100,
	"GEAR_CoffeeCup":          100,
	"GEAR_GreenTeaCup":        100,
	"GEAR_ReishiTea":          125,
	"GEAR_RoseHipTea":         100,
	"GEAR_BirchbarkTea":       100,
	"GEAR_CookedMeatDeer":     960,
	"GEAR_CookedMeatRabbit":   562,
	"GEAR_CuredMeat":          900,
	"GEAR_Carrot":             175,
	"GEAR_Potato":             175,
	"GEAR_AcornCooked":        80,
	"GEAR_BurdockPrepared":    275,
	"GEAR_CattailStalk":       150,
	"GEAR_OatsTin":            600,
}

// foodMass holds the cooked weight of meat and fish in kg, and the calories
// per kg, measured from real saves (1 kg of deer meat = 960 kcal).
type foodMass struct {
	KG  float64 // weight of one unit
	Cal float64 // calories per kg
}

var foodMasses = map[string]foodMass{
	"GEAR_CookedMeatDeer":   {1.0, 960},
	"GEAR_CookedMeatRabbit": {1.0, 562.5},
	"GEAR_CuredMeat":        {0.25, 3600},
}

// storedWeight converts a weight in kg to the game's nanogram scale.
func storedWeight(kg float64) float64 { return kg * 1e9 }

// weightNanoThreshold separates the two weight scales found in saves.
const weightNanoThreshold = 1000

// normalizeWeight converts a stored m_WeightKG value into kilograms. Values
// below 1000 are already kilograms (older saves), larger ones are nanograms.
func normalizeWeight(raw float64) float64 {
	if raw >= weightNanoThreshold {
		return raw / 1e9
	}
	return raw
}

// itemIcon returns the base64 WebP preview for an item, falling back to its
// category icon.
func itemIcon(prefab, category, icon string) string {
	if icon != "" {
		if data, ok := itemIconData[icon]; ok {
			return data
		}
	}
	// Items outside the catalog get the icon of their prefab name, when known.
	if icon == "" {
		if data, ok := itemIconData[strings.TrimPrefix(prefab, "GEAR_")]; ok {
			return data
		}
	}
	if data, ok := categoryIconData[category]; ok {
		return data
	}
	return ""
}

// iconDataURL wraps a base64 preview as an inline image source.
func iconDataURL(b64 string) string {
	if b64 == "" {
		return ""
	}
	return "data:image/webp;base64," + b64
}

// itemCategoryOf returns the catalog category for an item, "misc" otherwise.
func itemCategoryOf(prefab string) string {
	if d, ok := catalogByPrefab[prefab]; ok {
		return d.Category
	}
	return "misc"
}
