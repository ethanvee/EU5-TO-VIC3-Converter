package convert

import (
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func TestSizeArmies(t *testing.T) {
	s := &eu5.Save{
		Countries: map[int64]*eu5.Country{
			1: {ExpectedArmy: 30},  // 10k men in regiments, expects 30k
			2: {MaxManpower: 40},   // no regiments, no expected army: a quarter of 40k
			3: {ExpectedArmy: 100}, // decentralized: no army
		},
		Locations:      map[int]*eu5.Location{1: {ID: 1, Name: "a", Province: 7}, 2: {ID: 2, Name: "b", Province: 8}},
		ProvinceLevies: map[int64]map[int64]float64{7: {1: 20}, 8: {2: 5}},
	}
	for i := 0; i < 10; i++ {
		s.Subunits = append(s.Subunits, eu5.Subunit{Owner: 1, Home: 1, Type: "pikemen", Strength: 1})
	}
	s.Subunits = append(s.Subunits, eu5.Subunit{Owner: 1, Home: 1, Type: "pikemen", Strength: 1, Levy: true}) // raised levies don't count
	c := &converter{
		s:                 s,
		g:                 &v3.Game{ProvinceState: map[string]string{"x1": "STATE_A", "x2": "STATE_B"}},
		w:                 &World{Countries: map[string]*Country{"AAA": {Capital: "STATE_A"}, "BBB": {Capital: "STATE_B"}, "CCC": {Type: "decentralized"}}, Regions: map[string]map[string]*RegionState{"STATE_A": {"AAA": {Total: 2000}}, "STATE_B": {"BBB": {Total: 2000}, "CCC": {}}}},
		eu5ToTag:          map[int64]string{1: "AAA", 2: "BBB", 3: "CCC"},
		locW:              map[string][]provWeight{"a": {{Prov: "x1", W: 1}}, "b": {{Prov: "x2", W: 1}}},
		vanillaStateTotal: map[string]float64{"STATE_A": 2000, "STATE_B": 2000},
		opt:               Options{ArmySize: "eu5", Defs: &eu5.Defs{UnitCategory: map[string]string{"pikemen": "army_heavy_infantry"}}},
		logf:              func(string, ...any) {},
	}
	umap := map[string]unitLink{"army_heavy_infantry": {vic3: []string{"combat_unit_type_line_infantry"}}}
	// 40k men of regulars (AAA 30k, BBB 10k) for 40 battalions: one per 1000 men
	got := c.sizeArmies(umap, 40)
	want := map[string]map[unitKey]int{
		"AAA": {{"STATE_A", "army_heavy_infantry", false}: 30, {"STATE_A", "army_heavy_infantry", true}: 20},
		"BBB": {{"STATE_B", "army_heavy_infantry", false}: 10, {"STATE_B", "army_heavy_infantry", true}: 5},
	}
	if len(got) != len(want) {
		t.Fatalf("armies %v, want %v", got, want)
	}
	for tag, ks := range want {
		for k, n := range ks {
			if got[tag][k] != n {
				t.Errorf("%s %v: %d battalions, want %d (all: %v)", tag, k, got[tag][k], n, got[tag])
			}
		}
	}
}
