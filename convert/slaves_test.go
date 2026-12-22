package convert

import (
	"slices"
	"testing"

	"eu5tovic3/eu5"
)

func TestSplitSlaves(t *testing.T) {
	for _, x := range []struct {
		n            int
		share        float64
		free, slaves int
	}{{1000, 0, 1000, 0}, {1000, 0.35, 650, 350}, {1000, 0.05, 1000, 0}, {1000, 0.95, 0, 1000}, {1000, 1.2, 0, 1000}} {
		if f, s := splitSlaves(x.n, x.share); f != x.free || s != x.slaves {
			t.Errorf("splitSlaves(%d, %v) = %d, %d; want %d, %d", x.n, x.share, f, s, x.free, x.slaves)
		}
	}
}

func TestProvinceSlaves(t *testing.T) {
	c := &converter{
		s:    &eu5.Save{Pops: map[int64]*eu5.Pop{1: {Type: "slaves", Culture: 3, Religion: 4, Size: 2}, 2: {Type: "peasants", Culture: 3, Religion: 4, Size: 9}}},
		locW: map[string][]provWeight{"loc": {{"xA", 0.75}, {"xB", 0.25}}},
	}
	l := &eu5.Location{Name: "loc", PopIDs: []int64{1, 2}}

	c.s.Locations = map[int]*eu5.Location{1: l}
	got := c.provinceSlaves()
	if got["xA"][[2]int{3, 4}] != 1500 || got["xB"][[2]int{3, 4}] != 500 {
		t.Errorf("provinceSlaves = %v", got)
	}
	c.opt.SlavePops = "free"
	if c.provinceSlaves() != nil {
		t.Error("SlavePops = free still finds slaves")
	}
}

func TestSettleSlaves(t *testing.T) {
	pops := func() []PopOut {
		return []PopOut{{Culture: "a", Size: 600}, {Culture: "a", Size: 400, Slaves: true}, {Culture: "b", Size: 300, Slaves: true}}
	}
	free := []PopOut{{Culture: "a", Size: 1000}, {Culture: "b", Size: 300}}
	for _, x := range []struct {
		law, kind      string
		unincorporated bool
		want           []PopOut
	}{
		{"law_slave_trade", "converted", false, pops()},
		{"law_legacy_slavery", "converted", false, pops()},
		{"law_slavery_banned", "converted", false, free},
		{"", "converted", false, free},
		{"law_colonial_slavery", "converted", false, free},
		{"law_colonial_slavery", "converted", true, pops()},
		{"law_slave_trade", "native", false, free},
	} {
		r := &RegionState{Pops: pops(), Unincorporated: x.unincorporated}
		c := &converter{logf: func(string, ...any) {}, w: &World{Regions: map[string]map[string]*RegionState{"S": {"AAA": r}},
			Countries: map[string]*Country{"AAA": {Tag: "AAA", Kind: x.kind, Laws: []string{"law_monarchy", x.law}}}}}
		c.settleSlaves()
		if !slices.Equal(r.Pops, x.want) {
			t.Errorf("%s %s unincorporated %v: %v, want %v", x.kind, x.law, x.unincorporated, r.Pops, x.want)
		}
	}
}
