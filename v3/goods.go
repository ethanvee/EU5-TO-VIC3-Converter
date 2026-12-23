package v3

import (
	"path/filepath"

	"eu5tovic3/pdx"
)

// Good is what the converter needs to know of a good that can be traded.
type Good struct {
	Quantity float64 // how much one unit of trade moves
	People   bool    // people buy it for their daily needs
}

// defaultQuantity is GOODS_DEFAULT_TRADE_QUANTITY.
const defaultQuantity = 10

// LoadGoods reads the goods of the world market.
func (g *Game) LoadGoods() map[string]*Good {
	common := filepath.Join(g.Dir, "common")
	out := map[string]*Good{}
	eachFile(filepath.Join(common, "goods"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock && n.Str("tradeable", "yes") != "no" && n.Str("local", "no") != "yes" {
				out[n.Key] = &Good{Quantity: n.Float("traded_quantity", defaultQuantity)}
			}
		}
	})
	eachFile(filepath.Join(common, "pop_needs"), func(f string, ns []*pdx.Node) {
		for _, need := range ns {
			if need.Key == "popneed_leisure" { // a few rich people's yachts and hunting guns
				continue
			}
			for _, e := range need.Children {
				if g := out[e.Str("goods", "")]; e.Key == "entry" && g != nil {
					g.People = true
				}
			}
		}
	})
	return out
}

// buildingInfra is the infrastructure one level of each building uses. A
// building group without a value of its own has that of its parent.
func buildingInfra(common string, group map[string]string) map[string]float64 {
	groups := map[string]*pdx.Node{}
	eachFile(filepath.Join(common, "building_groups"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock {
				groups[n.Key] = n
			}
		}
	})
	const key = "infrastructure_usage_per_level"
	out := map[string]float64{}
	for b, name := range group {
		for i := 0; i < 10 && groups[name] != nil; i++ {
			if n := groups[name]; n.Get(key) != nil {
				out[b] = n.Float(key, 0)
				break
			}
			name = groups[name].Str("parent_group", "")
		}
	}
	return out
}
