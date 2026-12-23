package convert

import (
	"math"
	"sort"

	"eu5tovic3/pdx"
)

// Merchant ships. Trade centers can't trade without them, and the shipping
// lanes between a market capital and its separate coasts take them too. Ports
// make them, but not the smallest kind, the anchorage, on which more than a
// third of the ports of vanilla 1836 start.
//
// The 1836 ports are in the states that had the 1836 trade centers. Without
// this Korea has 11 trade centers and one port, and in a test conversion 69 of
// the 106 markets with trade centers started without enough ships.

const (
	merchantMarine = "merchant_marine"
	basicPort      = "pm_basic_port"
	// portLevels: levels supplyShips fills a port up to (vanilla's usual most).
	portLevels = 5
	// laneShips: merchant ships a shipping lane takes for each infrastructure
	// that is used at its far end.
	laneShips = 0.1
)

// supplyShips gives every market the ships it needs: first its anchorages
// become real ports, the largest first, then ports get more levels. New levels
// go to the harbours the countries of the market hold, by people, and only when
// those are full to their other coasts.
func (c *converter) supplyShips(gen econ) {
	center, basic := c.tech.PMs["pm_trade_center_trade_quantity_normal"], c.tech.PMs[basicPort]
	if gen == nil || c.opt.TradeCenters == "vanilla" || center == nil || basic == nil || center.In[merchantMarine] <= 0 || basic.Out[merchantMarine] <= 0 {
		return
	}
	market := c.markets()
	need := map[string]float64{}
	for _, owners := range gen {
		for o, bs := range owners {
			need[market(o)] += float64(bs[vicTradeCenter]) * center.In[merchantMarine]
		}
	}
	for k, ships := range c.laneNeeds() {
		need[market(k.o)] += ships
	}
	type anchored struct {
		k      subKey
		node   *pdx.Node
		levels int
	}
	made, idle, at := map[string]float64{}, map[string][]anchored{}, map[subKey]int{}
	for _, st := range sortedKeys(c.w.Buildings) {
		for _, o := range sortedKeys(c.w.Buildings[st]) {
			for _, b := range c.w.Buildings[st][o] {
				t, lv := buildingLevels(b)
				if t != port {
					continue
				}
				k := subKey{st, o}
				at[k] += lv
				if ships, _ := c.perLevel(b.Node, merchantMarine); ships > 0 {
					made[market(o)] += ships * float64(lv)
				} else {
					idle[market(o)] = append(idle[market(o)], anchored{k, b.Node, lv})
				}
			}
		}
	}
	perLevel := basic.Out[merchantMarine]
	turned, added, short := 0, 0, 0
	helped := map[string]bool{}
	for _, m := range sortedKeys(need) {
		lack := need[m] - made[m]
		if need[m] <= 0 || lack <= 0 {
			continue
		}
		sort.SliceStable(idle[m], func(i, j int) bool { return idle[m][i].levels > idle[m][j].levels })
		for _, p := range idle[m] {
			if lack <= 0 {
				break
			}
			setMethod(p.node, basicPort)
			lack -= perLevel * float64(p.levels)
			turned += p.levels
			helped[m] = true
		}
		for _, harbours := range []bool{true, false} {
			levels := int(math.Ceil(lack/perLevel - 1e-9))
			if levels <= 0 {
				break
			}
			people := map[string]float64{}
			key := map[string]subKey{}
			for _, st := range sortedKeys(c.w.Regions) {
				for o, r := range c.w.Regions[st] {
					if k := (subKey{st, o}); market(o) == m && c.canPort(k) && c.holdsPort(st, o) == harbours {
						people[st+" "+o], key[st+" "+o] = float64(r.Total), k
					}
				}
			}
			more := map[string]int{}
			fill(levels, people, func(s string) int { return portLevels - at[key[s]] - more[s] }, func(s string, lv int) { more[s] += lv })
			for _, s := range sortedKeys(more) {
				k := key[s]
				if more[s] == 0 {
					continue
				}
				c.addPort(k, more[s], basicPort)
				if c.lands != nil && !harbours && at[k] == 0 {
					c.lands.noHarbour[k] = true
				}
				at[k] += more[s]
				lack -= perLevel * float64(more[s])
				added += more[s]
				helped[m] = true
				c.report("trade    %-4s +%d port levels in %s for the merchant ships of the market of %s", k.o, more[s], k.st, m)
			}
		}
		if lack > 0 {
			short++
		}
	}
	if len(helped) > 0 {
		c.logf("Merchant ships: %d markets had too few for their trade centers and shipping lanes: %d port levels start as real ports instead of anchorages and %d are added. %d markets without enough coast have to buy theirs abroad.", len(helped), turned, added, short)
	}
}

// laneNeeds is the merchant ships that the shipping lane to every state part on
// a separate coast takes.
func (c *converter) laneNeeds() map[subKey]float64 {
	out := map[subKey]float64{}
	m := c.lands
	if m == nil {
		return out
	}
	for st, owners := range c.w.Buildings {
		for o, bs := range owners {
			k := subKey{st, o}
			if m.piece[k] == m.center[m.market[o]] || !c.linked(k) {
				continue
			}
			for _, b := range bs {
				t, lv := vanillaLevels(b.Node)
				out[k] += laneShips * c.tech.BuildingInfra[t] * float64(lv)
			}
		}
	}
	return out
}
