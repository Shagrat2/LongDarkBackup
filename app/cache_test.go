package main

import "testing"

func TestFormatSurvived(t *testing.T) {
	cases := []struct {
		hours float64
		want  string
	}{
		{0, "0 days 00:00:00"},
		{24, "1 days 00:00:00"},
		{96, "4 days 00:00:00"},
		{816.068359, "34 days 00:04:06"},
	}
	for _, c := range cases {
		if got := formatSurvived(c.hours); got != c.want {
			t.Errorf("formatSurvived(%v) = %q, want %q", c.hours, got, c.want)
		}
	}
}

func TestCalorieMax(t *testing.T) {
	if got := calorieMax(map[string]interface{}{}); got != 2500 {
		t.Fatalf("no misery cap = %v, want 2500", got)
	}
	withSour := map[string]interface{}{
		"m_MiseryManagerSerialized": `{"m_CurrentStage":3,"m_MiseryStages":[{"m_Afflictions":[]},{"m_Afflictions":["WeakConstitution"]},{"m_Afflictions":["SourStomach"]}]}`,
	}
	if got := calorieMax(withSour); got != 1500 {
		t.Fatalf("sour stomach cap = %v, want 1500", got)
	}
	beforeSour := map[string]interface{}{
		"m_MiseryManagerSerialized": `{"m_CurrentStage":1,"m_MiseryStages":[{"m_Afflictions":[]},{"m_Afflictions":["WeakConstitution"]},{"m_Afflictions":["SourStomach"]}]}`,
	}
	if got := calorieMax(beforeSour); got != 2500 {
		t.Fatalf("sour stomach not yet active cap = %v, want 2500", got)
	}
}

func TestMiseryConditionMax(t *testing.T) {
	if got := miseryConditionMax(map[string]interface{}{}); got != 100 {
		t.Fatalf("no afflictions cap = %v, want 100", got)
	}
	frost := map[string]interface{}{
		"m_FrostbiteSerialized": `{"m_LocationsWithActiveFrostbite":["HandL","HandR","FootL"]}`,
	}
	if got := miseryConditionMax(frost); got != 70 {
		t.Fatalf("frostbite cap = %v, want 70", got)
	}
	burns := map[string]interface{}{
		"m_BurnsSerialized": `{"m_ElapsedHours":1,"m_DurationHours":24}`,
	}
	if got := miseryConditionMax(burns); got != 75 {
		t.Fatalf("burns cap = %v, want 75", got)
	}
	paras := map[string]interface{}{
		"m_IntestinalParasitesSerialized": `{"m_HasParasites":true}`,
	}
	if got := miseryConditionMax(paras); got != 60 {
		t.Fatalf("parasites cap = %v, want 60", got)
	}
}

func TestFoodHeatState(t *testing.T) {
	cases := []struct {
		times       int
		heat, now   float64
		hot, cooled bool
	}{
		{0, 0, 100, false, false},
		{2, 100, 100, true, false},
		{2, 100, 100.5, true, false},
		{2, 100, 101.5, false, true},
	}
	for _, c := range cases {
		hot, cooled := foodHeatState(c.times, c.heat, c.now)
		if hot != c.hot || cooled != c.cooled {
			t.Fatalf("foodHeatState(%d,%v,%v)=(%v,%v), want (%v,%v)", c.times, c.heat, c.now, hot, cooled, c.hot, c.cooled)
		}
	}
}
