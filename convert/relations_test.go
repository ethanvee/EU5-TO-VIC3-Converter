package convert

import (
	"reflect"
	"testing"

	"eu5tovic3/eu5"
)

func TestOpinionOf(t *testing.T) {
	for _, x := range []struct {
		v     eu5.View
		rival bool
		want  float64
	}{
		{eu5.View{Opinion: 40}, false, 40},
		{eu5.View{Opinion: 40, Antagonism: 15}, false, -20},
		{eu5.View{Opinion: 40, Antagonism: -30}, false, 40}, // envoys don't make up for more than there was
		{eu5.View{Attitude: "friendly"}, false, 75},
		{eu5.View{Attitude: "friendly", Opinion: 120}, false, 120},
		{eu5.View{Attitude: "alarmed", Opinion: 10}, false, -20},
		{eu5.View{Attitude: "wary"}, false, 0},
		{eu5.View{Attitude: "domineering"}, false, 0},
		{eu5.View{Attitude: "planning_war", Opinion: 50}, false, -100},
		{eu5.View{Opinion: 50}, true, -100},
		{eu5.View{Opinion: -150}, true, -150},
		{eu5.View{Opinion: 90, AtWar: true}, false, -200},
		{eu5.View{Opinion: 500}, false, 200},
		{eu5.View{Antagonism: 400}, false, -200},
	} {
		if got := opinionOf(x.v, x.rival); got != x.want {
			t.Errorf("%+v rival %v: opinion %v, want %v", x.v, x.rival, got, x.want)
		}
	}
}

func TestBuildRelations(t *testing.T) {
	world := func() *converter {
		c := unionWorld()
		c.s.Views = []eu5.View{
			{From: 1, To: 5, Attitude: "friendly", Opinion: 150}, {From: 5, To: 1, Attitude: "friendly"}, // allies in a marriage union: capped
			{From: 1, To: 2, Opinion: -20}, {From: 2, To: 1, Opinion: -100}, // a king they don't like
			{From: 6, To: 4, Attitude: "friendly"}, {From: 4, To: 6, Attitude: "friendly"},
			{From: 6, To: 8, AtWar: true}, {From: 8, To: 6, AtWar: true},
			{From: 6, To: 7, AtWar: true},     // natives have no relations
			{From: 6, To: 11, Opinion: 100},   // became part of BIG
			{From: 9, To: 8, Opinion: 10},     // too little to matter, but it is the overlord
			{From: 9, To: 10, Antagonism: 25}, // one side only
		}
		c.eu5ToTag[11] = "BIG"
		c.s.Marriages = []eu5.Relation{{First: 4, Second: 10}, {First: 10, Second: 4}}
		for i := range c.s.Marriages {
			c.s.Marriages[i].Kind = "royal_marriage"
		}
		c.s.Rivals = [][2]int64{{5, 9}}
		c.readUnions()
		c.buildDiplomacy()
		c.w.Pacts = append(c.w.Pacts, Pact{First: "BIG", Second: "OVR", Type: "rivalry"})
		c.buildRelations()
		return c
	}
	got := world().w.Relations
	want := map[[2]string]int{
		{"BIG", "KNG"}: 80,  // (150+75)/2 x 0.3 + alliance 50 + marriage union 25
		{"JUN", "KNG"}: 20,  // -18 + 25 for the union, but a union needs some goodwill
		{"REP", "SML"}: 25,  // 75 x 0.3 = 22.5
		{"SML", "UND"}: -60, // at war
		{"BIG", "OVR"}: -20, // rivals: at least poor
		{"BIG", "SML"}: 50,  // a guarantee and a league
		{"BIG", "JUN"}: 25,  // the league
		{"JUN", "SML"}: 25,
		{"REP", "TEN"}: 25, // one marriage, though both count it
		{"KNG", "SML"}: 35, // a guarantee and the right of passage
		{"KNG", "REP"}: 25, // shares the king
		{"NIL", "TEN"}: 25,
		{"BIG", "VAS"}: 10,  // overlord and vassal
		{"OVR", "UND"}: 10,  // the same, and 10 of opinion on one side
		{"OVR", "TEN"}: -15, // -100 on one side
	}
	if !reflect.DeepEqual(got, want) {
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%v: %d, want %d", k, got[k], v)
			}
		}
		for k, v := range got {
			if _, ok := want[k]; !ok {
				t.Errorf("%v: %d, want nothing", k, v)
			}
		}
	}
	c := unionWorld()
	c.opt.Relations = "allies"
	if c.buildRelations(); c.w.Relations != nil {
		t.Errorf("Relations = allies gives %v", c.w.Relations)
	}
}
