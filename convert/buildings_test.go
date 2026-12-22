package convert

import (
	"testing"

	"eu5tovic3/pdx"
)

// Guangdong: the 1836 trade centers and ports of China, Britain and Portugal
// all go to one country.
func TestMergeBuildings(t *testing.T) {
	owned := func(kind, owner string, levels int, method string) *buildingOut {
		n := &pdx.Node{IsBlock: true, Children: []*pdx.Node{
			{Key: "building", Value: kind},
			{Key: "activate_production_methods", IsBlock: true, Children: []*pdx.Node{{Value: method}}},
			{Key: "add_ownership", IsBlock: true, Children: []*pdx.Node{
				{Key: "country", IsBlock: true, Children: []*pdx.Node{{Key: "country", Value: owner}, {Key: "levels", Value: itoa(levels)}}},
			}},
		}}
		return &buildingOut{n}
	}
	c := &converter{w: &World{Buildings: map[string]map[string][]*buildingOut{"S": {"CHI": {
		owned("building_port", "c:CHI", 1, "pm_anchorage"),
		owned("building_trade_center", "c:CHI", 32, "pm_normal"),
		owned("building_port", "c:CHI", 15, "pm_basic_port"),
		owned("building_trade_center", "c:RYU", 6, "pm_limited"),
		{testBuilding("building_temple", 2)},
		{testBuilding("building_temple", 3)},
	}}}}}
	if n := c.mergeBuildings(); n != 3 {
		t.Errorf("%d buildings joined, want 3", n)
	}
	bs := c.w.Buildings["S"]["CHI"]
	if len(bs) != 3 {
		t.Fatalf("%d buildings left, want 3", len(bs))
	}
	for i, w := range []struct {
		levels, owners int
		method         string
	}{{16, 1, "pm_basic_port"}, {38, 2, "pm_normal"}, {5, 0, ""}} {
		n := bs[i].Node
		_, lv := vanillaLevels(n)
		owners := len(n.Get("add_ownership").Kids())
		method := ""
		if m := n.ListOf("activate_production_methods"); len(m) == 1 {
			method = m[0]
		}
		if lv != w.levels || owners != w.owners || method != w.method {
			t.Errorf("%s: %d levels, %d owners, method %q; want %d, %d, %q", n.Str("building", ""), lv, owners, method, w.levels, w.owners, w.method)
		}
	}
}
