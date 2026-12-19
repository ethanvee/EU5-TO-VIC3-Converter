package convert

import (
	"eu5tovic3/eu5"
	"eu5tovic3/v3"
	"testing"
)

func TestTribalTaker(t *testing.T) {
	// state A (africa): p1 owned by 1, p2 tribal; state B (africa): p3 tribal, nobody owns land there;
	// state C (europe): p4 owned by 2 (capital in Europe), p5 tribal next to it.
	c := &converter{
		g: &v3.Game{ProvinceState: map[string]string{"p1": "A", "p2": "A", "p3": "B", "p4": "C", "p5": "C", "cap1": "A", "cap2": "C", "cap3": "C"}},
		s: &eu5.Save{
			Countries: map[int64]*eu5.Country{1: {Capital: 10}, 2: {Capital: 20}, 3: {Capital: 30}, 4: {Capital: 10}},
			Locations: map[int]*eu5.Location{10: {Name: "loc_a"}, 20: {Name: "loc_c"}, 30: {Name: "loc_c2"}},
			Subjects:  []eu5.Relation{{First: 2, Second: 3, Kind: "colonial_nation"}},
		},
		provOwnerID: map[string]int64{"p1": 1, "p2": eu5.Unowned, "p3": eu5.Unowned, "p4": 2, "p5": eu5.Unowned, "x": 3, "y": 4},
		locW:        map[string][]provWeight{"loc_a": {{"cap1", 1}}, "loc_c": {{"cap2", 1}}, "loc_c2": {{"cap3", 1}}},
		continentOf: map[string]string{"A": "africa", "B": "africa", "C": "europe"},
	}
	c.g.ProvinceState["x"], c.g.ProvinceState["y"] = "C", "A"
	takes := c.tribalTaker()
	cases := []struct {
		o    int64
		q    string
		want bool
	}{
		{1, "p2", true},  // holds land in the state, capital in Africa
		{1, "p3", false}, // holds nothing in state B
		{2, "p5", true},  // European country, European state
		{3, "p5", false}, // colonial nation
		{2, "p2", false}, // holds nothing in state A
		{4, "p2", true},  // holds y in state A, capital (loc_a) in Africa
	}
	for _, x := range cases {
		if got := takes(x.o, x.q); got != x.want {
			t.Errorf("takes(%d, %s) = %v, want %v", x.o, x.q, got, x.want)
		}
	}
	// a country whose capital is on another continent
	c.continentOf["A"] = "europe"
	c.continentOf["C"] = "africa"
	takes = c.tribalTaker()
	if takes(2, "p5") != true || takes(1, "p2") != true {
		t.Error("same continent after relabelling should still take")
	}
	c.continentOf["B"] = "asia"
	c.provOwnerID["z"], c.g.ProvinceState["z"] = 1, "B"
	if takes = c.tribalTaker(); takes(1, "p3") {
		t.Error("capital in europe (state A) took land in asia (state B)")
	}
}
