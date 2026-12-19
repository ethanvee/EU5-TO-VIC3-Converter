package convert

import (
	"reflect"
	"testing"
)

func TestEU5Taboos(t *testing.T) {
	rules := defaultTabooRules()
	rules.Threshold = 0.25             // the cases below were written for 0.25
	rules.Source["meat"] = "livestock" // as with "meat = livestock" turned on
	rules.Source["tobacco"] = "tobacco"
	rules.Source["tea"] = "tea"
	groups := map[string]map[string]float64{"muslim": {"wine": 0, "liquor": 0, "beer": 0}}
	rel := func(group string, demand map[string]float64, pop map[string]float64, bans ...string) *eu5Religion {
		d := &eu5Religion{Group: group, Demand: demand, PopDemand: pop, Bans: map[string]bool{}}
		if d.Demand == nil {
			d.Demand = map[string]float64{}
		}
		if d.PopDemand == nil {
			d.PopDemand = map[string]float64{}
		}
		for _, b := range bans {
			d.Bans[b] = true
		}
		return d
	}
	cases := []struct {
		name       string
		d          *eu5Religion
		want, near []string
	}{
		{"hindu", rel("dharmic", map[string]float64{"livestock": 0.25}, nil), []string{"meat"}, nil},
		{"miaphysite", rel("christian", map[string]float64{"livestock": 0.5}, nil), nil, nil},
		{"sunni", rel("muslim", nil, nil), []string{"liquor", "wine"}, nil},
		{"rite with bans", rel("christian", map[string]float64{"fish": 1.25}, nil, "wine", "beer", "liquor"), []string{"liquor", "wine"}, nil},
		{"hunting only", rel("x", map[string]float64{"wild_game": 0}, nil), nil, nil},
		{"raw off by default", rel("x", map[string]float64{"fish": 0, "silk": 0}, nil), nil, nil},
		{"pop demand", rel("x", nil, map[string]float64{"tobacco": -0.8}), []string{"tobacco"}, nil},
		{"both", rel("x", map[string]float64{"tea": 0.5}, map[string]float64{"tea": -0.5}), []string{"tea"}, nil},
	}
	for _, c := range cases {
		got, near, _ := eu5Taboos(c.name, c.d, groups, nil, rules)
		if len(got) == 0 {
			got = nil
		}
		if len(near) == 0 {
			near = nil
		}
		if !reflect.DeepEqual(got, c.want) || !reflect.DeepEqual(near, c.near) {
			t.Errorf("%s: got %v near %v, want %v near %v", c.name, got, near, c.want, c.near)
		}
	}
	// threshold 0.5 and the maximum: asceticism as the CK3 to EU5 converter writes it
	r5 := defaultTabooRules()
	ascetic := rel("x", map[string]float64{"fine_cloth": 0.5, "lacquerware": 0.5, "porcelain": 0.5, "silk": 0.5, "gems": 0.5}, nil)
	if got, _, _ := eu5Taboos("a", ascetic, groups, nil, r5); !reflect.DeepEqual(got, []string{"luxury_clothes", "luxury_furniture", "porcelain"}) {
		t.Errorf("ascetic: %v", got)
	}
	many := rel("x", map[string]float64{"wine": 0.5, "liquor": 0.5, "cloth": 0, "fine_cloth": 0, "paper": 0.5}, nil)
	got, _, dropped := eu5Taboos("m", many, groups, nil, r5)
	if !reflect.DeepEqual(got, []string{"clothes", "luxury_clothes", "wine"}) || !reflect.DeepEqual(dropped, []string{"liquor", "paper"}) {
		t.Errorf("max: %v dropped %v", got, dropped)
	}
	if got, _, _ := eu5Taboos("mia", rel("christian", map[string]float64{"livestock": 0.5}, nil), groups, nil, r5); len(got) != 0 {
		t.Errorf("miaphysite at 0.5: %v", got)
	}
	if r := loadTabooRules("../data"); r.Threshold != 0.5 || r.Max != 3 || !reflect.DeepEqual(r.Source, defaultTabooRules().Source) {
		t.Errorf("data/taboo_goods.txt differs from the defaults: %+v", r)
	}
}

func TestUnclothedFaiths(t *testing.T) {
	// data/religion_taboos.txt gives the Adamites a clothes taboo
	if u := UnclothedFaiths("../data", nil); !u["ck3_adamites"] {
		t.Errorf("unclothed faiths %v, want ck3_adamites", u)
	}
}
