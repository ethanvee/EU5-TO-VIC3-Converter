package convert

import (
	"eu5tovic3/eu5"
	"eu5tovic3/v3"
	"testing"
)

func TestGreatPowerLegacy(t *testing.T) {
	gp := func(score float64) *eu5.Country { return &eu5.Country{GreatPower: true, GreatPowerScore: score} }
	w := &World{Countries: map[string]*Country{
		"AAA": {Kind: "converted", Type: "recognized", EU5: gp(200)},
		"BBB": {Kind: "converted", Type: "recognized", EU5: gp(100)},
		"CCC": {Kind: "converted", Type: "recognized", EU5: gp(150)},                           // a subject
		"DDD": {Kind: "converted", Type: "unrecognized", EU5: gp(300)},                         // not recognized
		"EEE": {Kind: "converted", Type: "recognized", EU5: &eu5.Country{GreatPowerScore: 90}}, // no EU5 great power
		"FFF": {Kind: "converted", Type: "recognized", EU5: gp(50)},                            // beyond the top 2
	}, Order: []string{"AAA", "BBB", "CCC", "DDD", "EEE", "FFF"},
		Pacts: []Pact{{First: "AAA", Second: "CCC", Type: "puppet"}, {First: "AAA", Second: "BBB", Type: "alliance"}}}
	c := &converter{w: w, opt: Options{GreatPowerLegacy: 2}, logf: func(string, ...any) {}}
	c.greatPowerLegacy()
	want := map[string]int{"AAA": 120, "BBB": 90}
	for tag, cc := range w.Countries {
		if cc.PrestigeLegacy != want[tag] {
			t.Errorf("%s: legacy %d, want %d", tag, cc.PrestigeLegacy, want[tag])
		}
	}
	c.opt.GreatPowerLegacy = 0
	w.Countries["AAA"].PrestigeLegacy = 0
	c.greatPowerLegacy()
	if w.Countries["AAA"].PrestigeLegacy != 0 {
		t.Error("GreatPowerLegacy = 0 must give no legacy")
	}
}

func TestRankScale(t *testing.T) {
	g := &v3.Game{VanillaOwner: map[string]string{"p1": "AAA", "p2": "BBB", "p3": "TRB"},
		Countries: map[string]*v3.CountryDef{"AAA": {}, "BBB": {}, "TRB": {Type: "decentralized"}}}
	w := &World{Countries: map[string]*Country{}}
	for _, tag := range []string{"A1", "A2", "A3", "A4", "A5"} {
		w.Countries[tag] = &Country{}
		w.Order = append(w.Order, tag)
	}
	c := &converter{g: g, w: w, opt: Options{RankMode: "scaled"}, logf: func(string, ...any) {}}
	c.rankScale()
	if w.RankScale != 2.5 {
		t.Errorf("scale %v, want 2.5 (5 countries / 2 vanilla)", w.RankScale)
	}
	c.opt.RankMode = "vanilla"
	c.rankScale()
	if w.RankScale != 1 {
		t.Errorf("vanilla mode: scale %v, want 1", w.RankScale)
	}
}
