package convert

import (
	"fmt"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

// Each group must get the spread of tiers it has in vanilla.
func TestSizeScore(t *testing.T) {
	for _, g := range []struct {
		name  string
		tiers [6]float64
	}{{"big", bigTiers}, {"small", smallTiers}} {
		total := 0
		for _, n := range g.tiers {
			total += int(n)
		}
		var got [6]float64
		last := -1.0
		for i := 0; i < total; i++ {
			s := sizeScore((float64(i)+0.5)/float64(total), g.tiers)
			if s <= last || s > 100 {
				t.Fatalf("%s: place %d scores %.2f after %.2f", g.name, i, s, last)
			}
			last = s
			for tier, from := range tierStart {
				if s >= from {
					got[tier]++
					break
				}
			}
		}
		if got != g.tiers {
			t.Errorf("%s countries per tier: %v, want %v", g.name, got, g.tiers)
		}
	}
}

func TestAdvanceTree(t *testing.T) {
	buildings := map[string]*eu5.BuildingDef{
		"textile_mill":   {Category: "consumer_goods_category"},
		"stock_exchange": {Category: "trade_category"},
		"star_fort":      {Category: "defense_category"},
	}
	for _, x := range []struct {
		name string
		a    eu5.AdvanceDef
		want string
	}{
		{"a mill", eu5.AdvanceDef{Category: "dip", Buildings: []string{"textile_mill"}}, "production"},
		{"more output", eu5.AdvanceDef{Category: "dip", Goods: true}, "production"},
		{"a stock exchange", eu5.AdvanceDef{Category: "dip", Buildings: []string{"stock_exchange"}}, "society"},
		{"a star fort", eu5.AdvanceDef{Category: "dip", Buildings: []string{"star_fort"}}, "military"},
		{"trade", eu5.AdvanceDef{Category: "dip"}, "society"},
		{"government", eu5.AdvanceDef{Category: "adm"}, "society"},
		{"drill", eu5.AdvanceDef{Category: "mil"}, "military"},
	} {
		if got := advanceTree(&x.a, buildings); got != x.want {
			t.Errorf("%s: %s, want %s", x.name, got, x.want)
		}
	}
}

// Three large countries behind 97 small ones that all know a little more.
func TestBigCountriesAreComparedWithBigOnes(t *testing.T) {
	defs := &eu5.Defs{Advances: map[string]*eu5.AdvanceDef{}, Buildings: map[string]*eu5.BuildingDef{}}
	var all []string
	for i := 0; i < 200; i++ {
		a := fmt.Sprintf("a%d", i)
		defs.Advances[a] = &eu5.AdvanceDef{Age: 6, Category: []string{"adm", "mil", "dip"}[i%3], Goods: i%3 == 2}
		all = append(all, a)
	}
	c := &converter{logf: func(string, ...any) {}, s: &eu5.Save{Countries: map[int64]*eu5.Country{}}, opt: Options{Defs: defs},
		w: &World{Countries: map[string]*Country{}}, eu5ToTag: map[int64]string{}, tech: &v3.TechData{}}
	var ids []int64
	add := func(people float64, advances int) int64 {
		id := int64(len(ids))
		ids = append(ids, id)
		c.s.Countries[id] = &eu5.Country{ID: id, Population: people, AdvanceList: all[:advances]}
		return id
	}
	first, second, third := add(20000, 90), add(30000, 60), add(50000, 30)
	for i := 0; i < 97; i++ {
		add(100, 100+i)
	}
	size, world := c.scoresBySize(ids), c.scoresByWorld(ids)
	if world[first].soc > 5 {
		t.Errorf("world: the best large country scores %.0f, expected it near the bottom", world[first].soc)
	}
	a, b, d := size[first], size[second], size[third]
	if a.soc < 79 || b.soc < 63 || b.soc >= a.soc || d.soc < 30 || d.soc >= b.soc || !a.big {
		t.Errorf("size: the large countries score %.0f, %.0f and %.0f in society, want tiers 1-2, 2-3 and 4", a.soc, b.soc, d.soc)
	}
	// more advances never score lower within a group
	for i := 4; i < len(ids); i++ {
		if size[ids[i]].prod < size[ids[i-1]].prod || size[ids[i]].big {
			t.Fatalf("small country %d scores %.1f after %.1f", i, size[ids[i]].prod, size[ids[i-1]].prod)
		}
	}
	if best := size[ids[len(ids)-1]].prod; best < 95 || best >= 98 {
		t.Errorf("the best small country scores %.1f, want the top of tier 2", best)
	}
}
