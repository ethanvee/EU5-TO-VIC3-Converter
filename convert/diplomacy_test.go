package convert

import (
	"path/filepath"
	"testing"
)

func TestLoadDiplomaticMap(t *testing.T) {
	dataDir, _ := filepath.Abs("../data")
	c := &converter{opt: Options{DataDir: dataDir}}
	m := c.loadDiplomaticMap()
	want := map[string]string{
		"vassal": "vassal", "tributary": "tributary", "march": "puppet", "colonial_nation": "colony",
		"dominion": "dominion", "trade_company": "chartered_company", "personal_union": "personal_union",
		"alliance": "alliance", "guarantee": "guarantee_independence", "hanseatic_member": "power_bloc",
		"marriage_union": "defensive_pact", "defensive_league": "defensive_pact", "military_access": "military_access", "embargo_nation": "embargo",
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("%s -> %q, want %q", k, m[k], v)
		}
	}
	if _, ok := m["royal_marriage"]; ok {
		t.Errorf("royal_marriage is only a relations boost, got type %q", m["royal_marriage"])
	}
	b := c.loadBoosts()
	for k, v := range map[string]float64{"alliance": 50, "royal_marriage": 25, "personal_union": 25, "defensive_league": 25, "vassal": 10, "embargo_nation": 0} {
		if b[k] != v {
			t.Errorf("%s is worth %v relations, want %v", k, b[k], v)
		}
	}
}

func TestValidSubjectType(t *testing.T) {
	rec := &Country{Type: "recognized"}
	unrec := &Country{Type: "unrecognized"}
	col := &Country{Type: "colonial"}
	dec := &Country{Type: "decentralized"}
	cases := []struct {
		t         string
		over, sub *Country
		want      string
	}{
		{"vassal", unrec, unrec, "vassal"},
		{"vassal", rec, unrec, "puppet"},
		{"tributary", rec, rec, "protectorate"},
		{"puppet", unrec, rec, "vassal"},
		{"colony", rec, col, "colony"},
		{"colony", rec, unrec, "puppet"},
		{"colony", unrec, col, "vassal"},
		{"dominion", rec, rec, "protectorate"},
		{"dominion", rec, col, "dominion"},
		{"chartered_company", unrec, unrec, "tributary"},
		{"personal_union", unrec, rec, "personal_union"},
		{"puppet", rec, col, "colony"},
		{"vassal", dec, unrec, ""},
		{"vassal", unrec, dec, ""},
	}
	for _, cs := range cases {
		if got := validSubjectType(cs.t, cs.over, cs.sub); got != cs.want {
			t.Errorf("%s %s->%s: got %q want %q", cs.t, cs.over.Type, cs.sub.Type, got, cs.want)
		}
	}
}
