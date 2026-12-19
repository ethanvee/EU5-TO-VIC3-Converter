package convert

import (
	"math"
	"testing"

	"eu5tovic3/eu5"
)

func TestIndustryTiers(t *testing.T) {
	it := &industryTiers{memo: map[string]int{}, defs: map[string]*eu5.BuildingDef{
		"cloth_guild":       {Category: "consumer_goods_category", Employment: "guild_employment"},
		"cloth_workshop":    {Category: "consumer_goods_category", Employment: "workshop_employment", Obsolete: "cloth_guild"},
		"cloth_manufactory": {Category: "consumer_goods_category", Employment: "manufactory_employment", Obsolete: "cloth_workshop"},
		"textile_mill":      {Category: "consumer_goods_category", IsMill: true, Obsolete: "cloth_manufactory"},
		"odd_step":          {Category: "basic_industry_category", Obsolete: "cloth_workshop"},
	}}
	for name, want := range map[string]int{"cloth_guild": 1, "cloth_workshop": 2, "cloth_manufactory": 3, "textile_mill": 4, "odd_step": 3, "some_factory": 4, "rural_x": 1} {
		if got := it.tier(name); got != want {
			t.Errorf("tier(%s) = %d, want %d", name, got, want)
		}
	}
	for _, c := range []struct {
		lv   float64
		tier int
		want float64
	}{{5, 1, 0.5}, {14, 1, 5}, {3, 2, 3}, {3, 3, 6}, {3, 4, 12}} {
		if got := tierWeight(c.lv, c.tier); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("tierWeight(%v, %d) = %v, want %v", c.lv, c.tier, got, c.want)
		}
	}
}

func TestIndustryShares(t *testing.T) {
	a, b := subKey{"A", "X"}, subKey{"B", "Y"}
	got := industryShares(map[subKey]float64{a: 3}, nil, map[subKey]float64{a: 1, b: 1})
	if math.Abs(got[a]-(0.75+0.125)) > 1e-9 || math.Abs(got[b]-0.125) > 1e-9 {
		t.Errorf("industryShares = %v", got)
	}
	// no production at all: the other scores alone
	got = industryShares(nil, map[subKey]float64{b: 2})
	if got[b] != 1 {
		t.Errorf("industryShares without production = %v", got)
	}
}
