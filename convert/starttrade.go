package convert

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// StartingTrade = needs (the default). In vanilla 1836 trade is going on when
// the game begins: Britain imports the sulfur, cotton and iron its factories
// need, Sweden exports iron and China silk. A converted world started with
// empty trade centers. The game fills them itself in its first weeks, but by
// what sells best that day, and then keeps it: a new trade has to be twice as
// good to replace an old one. In a test game that left 27% of the buildings in
// trading countries without the goods they need after the first year.
//
// Now the trade centers start with what the industries lack:
//
//   - a market whose buildings make less than half of a good they need imports
//     it up to 60%, as vanilla's imports do; below half, Victoria 3 calls it a
//     shortage and the buildings make less;
//   - the goods come from markets that make more than they need, so the world
//     market has what is bought. Goods people buy too are exported only up to
//     a quarter of what is made, as American cotton is in vanilla;
//   - first come the merchant ships a landlocked market can't trade without,
//     then a little of every good a market has none of: without any of it
//     buildings make 75% less, with too little of it at most 50%;
//   - when the world can't spare enough of a good, as with iron, every market
//     gets the same part of what it lacks. One with too few trade centers
//     takes the goods first that keep most people at work for each unit;
//   - at most half of a trade center is taken. The rest is for the game.
//
// Landlocked markets get the right to trade through a neighbour (markets.go).
//
// The opium of the Opium Wars comes on top of it (opium.go).
//
// StartingTrade = off leaves the trade centers empty but for that opium and gives
// no treaties (V1.24).

const (
	// tradePerLevel is the trade capacity of one trade center level.
	tradePerLevel = 10
	// tradeStart is the part of the capacity that is taken at the start.
	tradeStart = 0.5
	// shortSupply: a market that makes less than this part of what its
	// buildings use is short of a good; imports bring it to enoughSupply.
	shortSupply, enoughSupply = 0.5, 0.6
	// exportPlenty is the part of its surplus a market exports, exportPeople the
	// most it exports of what it makes of a good that people buy too.
	exportPlenty, exportPeople = 0.75, 0.25
)

// TradeLine is what the trade centers of a state part import (Units above 0)
// or export of a good.
type TradeLine struct {
	State, Country, Good string
	Units                int
}

// sortTrade puts the lines of a state, and in it those of a country, together.
func sortTrade(lines []TradeLine) {
	sort.Slice(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if a.State != b.State {
			return a.State < b.State
		}
		if a.Country != b.Country {
			return a.Country < b.Country
		}
		return a.Good < b.Good
	})
}

// goodUse is what buildings do with a good.
type goodUse struct{ made, used, jobs float64 }

// startingTrade fills part of the trade centers with what the industries lack.
func (c *converter) startingTrade() {
	if c.opt.StartingTrade == "off" {
		return
	}
	market := c.markets()
	// what every market and state part makes and uses
	type key struct {
		at   string // market, or state and country
		good string
	}
	all, part := map[key]*goodUse{}, map[key]*goodUse{}
	add := func(m map[key]*goodUse, k key, made, used, jobs float64) {
		u := m[k]
		if u == nil {
			u = &goodUse{}
			m[k] = u
		}
		u.made += made
		u.used += used
		if used > 0 {
			u.jobs += jobs
		}
	}
	name := func(k subKey) string { return k.st + " " + k.o }
	room := map[string]map[subKey]int{} // market -> trade centers -> capacity to fill
	capacity := 0
	for _, st := range sortedKeys(c.w.Buildings) {
		for _, o := range sortedKeys(c.w.Buildings[st]) {
			k := subKey{st, o}
			for _, b := range c.w.Buildings[st][o] {
				t, lv := vanillaLevels(b.Node)
				made, used := map[string]float64{}, map[string]float64{}
				for _, pm := range c.startsOn(b.Node) {
					if d := c.tech.PMs[pm]; d != nil {
						for g, v := range d.Out {
							made[g] += v * float64(lv)
						}
						for g, v := range d.In {
							used[g] += v * float64(lv)
						}
					}
				}
				jobs := c.tech.BuildingJobs[t] * float64(lv)
				for g, v := range made {
					add(all, key{market(o), g}, v, 0, 0)
					add(part, key{name(k), g}, v, 0, 0)
				}
				for g, v := range used {
					add(all, key{market(o), g}, 0, v, jobs)
					add(part, key{name(k), g}, 0, v, jobs)
				}
				if t == vicTradeCenter && c.reachesWorld(k) {
					capacity += lv * tradePerLevel
					if n := int(float64(lv*tradePerLevel) * tradeStart); n > 0 {
						if room[market(o)] == nil {
							room[market(o)] = map[subKey]int{}
						}
						room[market(o)][k] += n
					}
				}
			}
		}
	}
	free := func(m string) (n int) {
		for _, v := range room[m] {
			n += v
		}
		return n
	}

	goods := c.g.LoadGoods()
	type want struct {
		market, good string
		units        int
		weight       float64 // people at work for each unit
	}
	var wants []want
	plenty := map[string]map[string]int{} // good -> market -> units it can export
	for k, u := range all {
		g := goods[k.good]
		if g == nil || g.Quantity <= 0 || room[k.at] == nil {
			continue
		}
		if u.used > 0 && u.made < shortSupply*u.used {
			n := int(math.Ceil((enoughSupply*u.used - u.made) / g.Quantity))
			wants = append(wants, want{k.at, k.good, n, u.jobs / float64(n)})
		}
		spare := exportPlenty * (u.made - u.used)
		if g.People {
			spare = math.Min(u.made-u.used, exportPeople*u.made)
		}
		if n := int(spare / g.Quantity); n > 0 {
			if plenty[k.good] == nil {
				plenty[k.good] = map[string]int{}
			}
			plenty[k.good][k.at] = n
		}
	}
	sort.Slice(wants, func(i, j int) bool {
		a, b := wants[i], wants[j]
		if a.weight != b.weight {
			return a.weight > b.weight
		}
		if a.market != b.market {
			return a.market < b.market
		}
		return a.good < b.good
	})
	lines := map[TradeLine]int{} // line without units -> units
	// book takes one unit of the trade centers of a market, in the state that
	// makes or uses most of the good for what it trades already
	book := func(m, good string, sign int) {
		var best subKey
		score := -1.0
		for _, k := range sortedSubKeys(room[m]) {
			if room[m][k] <= 0 {
				continue
			}
			s := 0.0
			if u := part[key{name(k), good}]; u != nil && sign > 0 {
				s = u.used
			} else if u != nil {
				s = u.made
			}
			s = (s + 1) / float64(1+max(1, sign*lines[TradeLine{State: k.st, Country: k.o, Good: good}]))
			if s > score {
				best, score = k, s
			}
		}
		room[m][best]--
		lines[TradeLine{State: best.st, Country: best.o, Good: good}] += sign
	}
	importers, exporters := map[string]bool{}, map[string]bool{}
	open := map[string]int{} // market -> units it still wants to import
	for _, w := range wants {
		open[w.market] += w.units
	}
	// buy lets a market import up to n units from whoever can spare most,
	// if possible from markets whose trade centers have room for it besides
	// what they want to import themselves
	buy := func(m, good string, n int) (got int) {
		for ; got < n && free(m) > 0; got++ {
			from, most, roomy := "", 0, false
			for _, x := range sortedKeys(plenty[good]) {
				n, f := plenty[good][x], free(x)
				if r := f > open[x]; n > 0 && f > 0 && (r && !roomy || r == roomy && n > most) {
					from, most, roomy = x, n, r
				}
			}
			if from == "" {
				break
			}
			plenty[good][from]--
			open[m]--
			book(from, good, -1)
			book(m, good, 1)
			importers[m], exporters[from] = true, true
		}
		return got
	}
	bought := make([]int, len(wants))
	for i, w := range wants {
		if w.good == merchantMarine {
			bought[i] = buy(w.market, w.good, w.units)
		}
	}
	for i, w := range wants {
		if bought[i] == 0 && all[key{w.market, w.good}].made == 0 {
			bought[i] = buy(w.market, w.good, 1)
		}
	}
	// everybody's part of what the world can still spare
	spare, lack := map[string]int{}, map[string]map[string]float64{}
	for g, ms := range plenty {
		for _, n := range ms {
			spare[g] += n
		}
	}
	for i, w := range wants {
		if lack[w.good] == nil {
			lack[w.good] = map[string]float64{}
		}
		lack[w.good][w.market] = float64(w.units - bought[i])
	}
	fair := map[key]int{}
	for g, ms := range lack {
		for _, p := range largestRemainder(spare[g], ms) {
			fair[key{p.key, g}] = p.n
		}
	}
	for i, w := range wants {
		bought[i] += buy(w.market, w.good, min(w.units-bought[i], fair[key{w.market, w.good}]))
	}
	// what some had no room for goes to the others
	moved, asked := map[string]int{}, 0
	for i, w := range wants {
		bought[i] += buy(w.market, w.good, w.units-bought[i])
		moved[w.good] += bought[i]
		asked += w.units
		u := all[key{w.market, w.good}]
		c.report("trade    %-4s imports %d of the %d units of %s it lacks: its buildings make %.0f and use %.0f, now %.0f%%",
			w.market, bought[i], w.units, w.good, u.made, u.used, 100*(u.made+float64(bought[i])*goods[w.good].Quantity)/u.used)
	}
	for l, n := range lines {
		if n != 0 {
			l.Units = n
			c.w.Trade = append(c.w.Trade, l)
		}
	}
	sortTrade(c.w.Trade)
	total := 0
	names := sortedKeys(moved)
	sort.SliceStable(names, func(i, j int) bool { return moved[names[i]] > moved[names[j]] })
	var parts []string
	for _, g := range names {
		if moved[g] > 0 {
			total += moved[g]
			parts = append(parts, fmt.Sprintf("%s %.0f", strings.ReplaceAll(g, "_", " "), float64(moved[g])*goods[g].Quantity))
		}
	}
	if total > 0 {
		c.logf("Starting trade: %d markets import what their buildings lack most from %d others (%s a week). It takes %d of the %d units the trade centers can trade; %d more were needed.",
			len(importers), len(exporters), strings.Join(parts, ", "), 2*total, capacity, asked-total)
	}
}
