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
	// kindWeapon is a rifle or bow carrying m_WeaponItemSerialized.m_Clip.
	kindWeapon
)

// itemDef describes one prefab that can be added to the inventory.
type itemDef struct {
	Prefab   string
	Category string // food, fire, weapons, tools, medicine, materials, clothing, keys, notes, misc
	Icon     string // preview key from itemIconData, empty when there is none
	Kind     itemKind
	Cal      float64 // calories for kindFood
	WeightKG float64 // weight of one piece, 0 when the game derives it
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

// weaponPrefabs are gear items whose serialized gear requires
// m_WeaponItemSerialized (the ammo clip). Ammo and casings are stacks, not
// weapons, and cleaning kits/scabbards are plain misc items.
var weaponPrefabs = map[string]bool{
	"GEAR_Rifle":            true,
	"GEAR_Rifle_Barbs":      true,
	"GEAR_Rifle_Vaughns":    true,
	"GEAR_Bow":              true,
	"GEAR_Bow_Manufactured": true,
}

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
	if weaponPrefabs[prefab] {
		return kindWeapon
	}
	return kindMisc
}

// buildCatalog merges the generated prefab list with kinds and calorie data.
func buildCatalog() []itemDef {
	out := make([]itemDef, 0, len(catalogEntries))
	for _, e := range catalogEntries {
		d := itemDef{Prefab: e.Prefab, Category: e.Category, Icon: e.Icon, Kind: kindByCategory(e.Prefab, e.Category)}
		applyFoodShape(&d)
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
	// Meat: one game piece's calories. Its weight is in meatWeights.
	"GEAR_CookedMeatDeer":   1000, // 0.25 kg
	"GEAR_CookedMeatRabbit": 450,  // 1 kg
	"GEAR_CuredMeat":        900,  // 0.25 kg
	"GEAR_Carrot":           175,
	"GEAR_Potato":           175,
	"GEAR_AcornCooked":      80,
	"GEAR_BurdockPrepared":  275,
	"GEAR_CattailStalk":     150,
	"GEAR_OatsTin":          600,
}

// foodMasses holds the calories per kg of meat.
var foodMasses = map[string]foodMass{
	"GEAR_CookedMeatDeer":   {Cal: 4000}, // 0.25 kg pieces of 1000 kcal
	"GEAR_CookedMeatRabbit": {Cal: 450},  // 1 kg pieces
	"GEAR_CuredMeat":        {Cal: 3600}, // 0.25 kg pieces of 900 kcal
}

// foodMass is the calories per kg of meat. Cooking lowers the calories per
// kg, curing raises them.
type foodMass struct {
	Cal float64
}

// foodWeights holds the weight of one piece of packaged food in kg.
var foodWeights = map[string]float64{
	"GEAR_BeefJerky":          0.1,
	"GEAR_CandyBar":           0.1,
	"GEAR_GranolaBar":         0.1,
	"GEAR_EnergyBar":          0.1,
	"GEAR_KetchupChips":       0.1,
	"GEAR_PinnacleCanPeaches": 0.5,
	"GEAR_MapleSyrup":         0.5,
}

// meatWeights is the weight of one piece of meat. Together with the calories
// per kg in foodMasses it gives the calorie value of a single piece.
var meatWeights = map[string]float64{
	"GEAR_CookedMeatDeer":   0.25,
	"GEAR_CookedMeatRabbit": 1,
	"GEAR_CuredMeat":        0.25,
}

// foodSpec describes how an added food item is measured. Pieces are what the
// player counts; calories is what one piece carries.
type foodSpec struct {
	PieceKG float64 // weight of one piece the player adds
	Cal     float64 // calories in one piece
}

// foodSpecs returns the editor's view of a food item, derived from the tables
// above: meat and jerky count in pieces sized to one game portion, packaged
// food in single items. A zero PieceKG means the game derives the weight.
func foodSpecs(prefab string) (foodSpec, bool) {
	d, ok := catalogByPrefab[prefab]
	if !ok || d.Kind != kindFood {
		return foodSpec{}, false
	}
	if fm, ok := foodMasses[prefab]; ok {
		return foodSpec{PieceKG: d.WeightKG, Cal: d.WeightKG * fm.Cal}, true
	}
	return foodSpec{PieceKG: d.WeightKG, Cal: d.Cal}, true
}

// applyFoodShape sets the weight of one piece for a catalog entry and marks
// any prefab that has a calorie value as food.
func applyFoodShape(d *itemDef) {
	if cal, ok := foodCalories[d.Prefab]; ok {
		d.Kind = kindFood
		d.Cal = cal
	}
	if d.Kind != kindFood {
		return
	}
	if w, ok := foodWeights[d.Prefab]; ok {
		d.WeightKG = w
	}
	if w, ok := meatWeights[d.Prefab]; ok {
		d.WeightKG = w
	}
}

// pieceCalories returns the calories of one added piece: the meat weight times
// its calories per kg, or the packaged food's own calorie value.
func pieceCalories(prefab string) float64 {
	if sp, ok := foodSpecs(prefab); ok {
		return sp.Cal
	}
	return 0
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
