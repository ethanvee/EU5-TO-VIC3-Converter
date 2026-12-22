package convert

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// TradeCenters = eu5 (the default). Trade centers have no EU5 building in the
// table, so they stayed in the states that had them in vanilla 1836: England,
// France and the American coast kept theirs, mostly empty in a 20-year test
// game, while Africa, the fifth trader of that EU5 world, started with one.
//
// Now a country gets its part of EU5's foreign trade: the goods its merchants
// moved between markets, unless both lie in its own or its subjects' land. No
// country gets more than the largest had in vanilla. What that leaves goes
// first to countries of a million people with a market of their own that traded
// in EU5 and would have no trade center, without which a market can't trade at
// all, and then to the others by their EU5 wealth, because rich economies have
// most to trade.
//
// Within a country they stand where EU5's trade was: half by the goods that
// passed through the market centers there, half by the trade buildings.

const (
	vicTradeCenter = "building_trade_center"
	// tradeJobs is the most of a state's jobs trade centers may take.
	tradeJobs = 0.10
	// tradeMarket is the people an independent trader needs for its first one.
	tradeMarket = 1000000
)

// tradeCenters is the level of the trade centers in every state part, nil when
// they stay as in vanilla. wealth is the EU5 wealth of the state parts and
// scale the size of the economy.
func (c *converter) tradeCenters(scale float64, wealth map[subKey]float64) map[subKey]int {
	if c.opt.TradeCenters == "vanilla" {
		return nil
	}
	if len(c.s.Trades) == 0 {
		c.logf("Trade centers: the save has no EU5 trades, so they stay where vanilla 1836 has them.")
		return nil
	}
	vanilla, byOwner := 0, map[string]int{}
	for _, vb := range c.g.Buildings {
		if t, lv := vanillaLevels(vb.Node); t == vicTradeCenter {
			vanilla += lv
			byOwner[vb.Owner] += lv
		}
	}
	most := 0
	for _, lv := range byOwner {
		most = max(most, lv)
	}
	if vanilla == 0 {
		return nil
	}
	// a richer world than vanilla's builds more itself: full ones expand
	size := math.Min(1, scale)
	total := int(math.Round(size * float64(vanilla)))
	limit := max(1, int(math.Round(size*float64(most))))

	trade, traffic := c.foreignTrade()
	if len(trade) == 0 {
		c.logf("Trade centers: no converted country traded in EU5, so they stay where vanilla 1836 has them.")
		return nil
	}
	place := c.tradePlaces(traffic, wealth)
	jobs := c.jobsPerLevel(vicTradeCenter)
	room := map[subKey]int{}
	for _, k := range sortedSubKeys(place) {
		if reg := c.w.Regions[k.st][k.o]; reg != nil && c.canTrade(k) {
			room[k] = int(float64(reg.Total) * workingAdultRatio * maxEmployment * tradeJobs / jobs)
		}
	}
	for k, most := range c.closedPorts() {
		if n, ok := room[k]; ok {
			room[k] = min(n, most)
		}
	}
	roomOf := map[string]int{}
	for k, n := range room {
		roomOf[k.o] = min(limit, roomOf[k.o]+n)
	}
	rich := map[string]float64{}
	for _, k := range sortedSubKeys(wealth) {
		rich[k.o] += wealth[k]
	}
	people := map[string]int{}
	for _, regs := range c.w.Regions {
		for o, r := range regs {
			people[o] += r.Total
		}
	}
	ownMarket := func(o string) bool { return people[o] >= tradeMarket && !c.isSubject(o) }
	n, first := shareTradeCenters(total, trade, rich, roomOf, ownMarket)

	out := map[subKey]int{}
	for _, o := range sortedKeys(n) {
		at := map[string]float64{}
		for k, w := range place {
			if k.o == o && room[k] > 0 {
				at[k.st] = w
			}
		}
		fill(n[o], at, func(st string) int { return room[subKey{st, o}] - out[subKey{st, o}] },
			func(st string, lv int) { out[subKey{st, o}] += lv })
	}
	c.logTradeCenters(total, trade, n, first)
	return out
}

// shareTradeCenters divides total levels between the countries: by trade, then
// one for every trader with a market of its own that has none, the rest by
// wealth. Nobody gets more than room allows. first is what trade alone gives.
func shareTradeCenters(total int, trade, wealth map[string]float64, room map[string]int, ownMarket func(string) bool) (n, first map[string]int) {
	n, first = map[string]int{}, map[string]int{}
	left := total
	for _, p := range largestRemainder(total, trade) {
		if lv := min(p.n, room[p.key]); lv > 0 {
			n[p.key], first[p.key] = lv, lv
			left -= lv
		}
	}
	traders := sortedKeys(trade)
	sort.SliceStable(traders, func(i, j int) bool { return trade[traders[i]] > trade[traders[j]] })
	for _, o := range traders {
		if left > 0 && trade[o] > 0 && n[o] == 0 && room[o] > 0 && ownMarket(o) {
			n[o]++
			left--
		}
	}
	rich := map[string]float64{}
	for o, t := range trade {
		if t > 0 {
			rich[o] = wealth[o]
		}
	}
	fill(left, rich, func(o string) int { return room[o] - n[o] }, func(o string, lv int) { n[o] += lv })
	return n, first
}

// fill divides n levels by weight between the keys that have room; what does
// not fit goes to the others.
func fill(n int, weight map[string]float64, room func(string) int, take func(string, int)) {
	for n > 0 {
		open := map[string]float64{}
		for k, w := range weight {
			if w > 0 && room(k) > 0 {
				open[k] = w
			}
		}
		before := n
		for _, p := range largestRemainder(n, open) {
			lv := min(p.n, room(p.key))
			take(p.key, lv)
			n -= lv
		}
		if n == before {
			return
		}
	}
}

// foreignTrade is the goods each country's merchants moved in EU5, without the
// trade inside its own realm (itself, its overlord and their subjects), and the
// foreign trade that passed through each market center (EU5 location).
func (c *converter) foreignTrade() (map[string]float64, map[int]float64) {
	over := map[int64]int64{}
	for _, r := range c.s.Subjects {
		over[r.Second] = r.First
	}
	realm := func(id int64) int64 {
		for range 6 {
			o, ok := over[id]
			if !ok {
				break
			}
			id = o
		}
		return id
	}
	trade, traffic := map[string]float64{}, map[int]float64{}
	for _, t := range c.s.Trades {
		a, b := c.s.Locations[t.From], c.s.Locations[t.To]
		if a == nil || b == nil {
			continue
		}
		me := realm(t.Owner)
		if t.From != t.To {
			if realm(a.Owner) == me && realm(b.Owner) == me {
				continue
			}
			traffic[t.From] += t.Size
		}
		traffic[t.To] += t.Size
		// a trading company without land in Victoria 3 trades for its overlord
		id, tag := t.Owner, c.eu5ToTag[t.Owner]
		for i := 0; tag == "" && i < 6; i++ {
			o, ok := over[id]
			if !ok {
				break
			}
			id, tag = o, c.eu5ToTag[o]
		}
		if tag != "" {
			trade[tag] += t.Size
		}
	}
	return trade, traffic
}

// tradePlaces is where in its land each country's trade centers belong: the
// parts of a country add up to about 1. A country with neither a market center
// nor trade buildings goes by wealth.
func (c *converter) tradePlaces(traffic map[int]float64, wealth map[subKey]float64) map[subKey]float64 {
	at := func(score map[subKey]float64, loc int, v float64) {
		l := c.s.Locations[loc]
		if l == nil || v <= 0 {
			return
		}
		for _, pw := range c.locW[l.Name] {
			if st, o := c.g.ProvinceState[pw.Prov], c.w.ProvOwner[pw.Prov]; st != "" && o != "" {
				score[subKey{st, o}] += v * pw.W
			}
		}
	}
	centers, buildings := map[subKey]float64{}, map[subKey]float64{}
	for _, id := range sortedInts(traffic) {
		at(centers, id, traffic[id])
	}
	if c.opt.Defs != nil {
		for _, b := range c.s.Buildings {
			if d := c.opt.Defs.Buildings[b.Type]; d != nil && d.Category == "trade_category" {
				at(buildings, b.Location, float64(b.Level))
			}
		}
	}
	out := map[subKey]float64{}
	for _, score := range []map[subKey]float64{centers, buildings} {
		addParts(out, score, func(string) bool { return true })
	}
	has := map[string]bool{}
	for k := range out {
		has[k.o] = true
	}
	addParts(out, wealth, func(o string) bool { return !has[o] })
	return out
}

// addParts adds each state part's part of its country's score.
func addParts(out, score map[subKey]float64, ok func(string) bool) {
	sum := map[string]float64{}
	for _, k := range sortedSubKeys(score) {
		sum[k.o] += score[k]
	}
	for k, v := range score {
		if v > 0 && ok(k.o) {
			out[k] += v / sum[k.o]
		}
	}
}

// canTrade: isolationism forbids trade, and tribal nations have no trade centers.
func (c *converter) canTrade(k subKey) bool {
	cc := c.w.Countries[k.o]
	if cc == nil || cc.Type == "decentralized" {
		return false
	}
	for _, l := range cc.Laws {
		switch l {
		case "law_isolationism":
			return false
		case "law_canton_system":
			return k.st == "STATE_GUANGDONG"
		case "law_sakoku":
			return k.st == "STATE_KYUSHU"
		}
	}
	return true
}

// closedPorts: sakoku allows five levels in Kyushu.
func (c *converter) closedPorts() map[subKey]int {
	out := map[subKey]int{}
	for o, cc := range c.w.Countries {
		for _, l := range cc.Laws {
			if l == "law_sakoku" {
				out[subKey{"STATE_KYUSHU", o}] = 5
			}
		}
	}
	return out
}

func (c *converter) isSubject(tag string) bool {
	for _, r := range c.s.Subjects {
		if c.eu5ToTag[r.Second] == tag {
			return true
		}
	}
	return false
}

func (c *converter) logTradeCenters(total int, trade map[string]float64, n, first map[string]int) {
	sum, world, byTrade := 0, 0.0, 0
	for _, o := range sortedKeys(trade) {
		world += trade[o]
	}
	tags := sortedKeys(n)
	sort.SliceStable(tags, func(i, j int) bool { return n[tags[i]] > n[tags[j]] })
	var parts []string
	for _, o := range tags {
		sum += n[o]
		byTrade += first[o]
		c.report("trade    %-4s %d trade center levels (%d by trade), %.2f%% of EU5's foreign trade", o, n[o], first[o], 100*trade[o]/world)
		if len(parts) < 15 {
			parts = append(parts, fmt.Sprintf("%s %d", o, n[o]))
		}
	}
	c.logf("Trade centers: %d of %d levels in %d countries, %d by their part of EU5's foreign trade and %d to traders without one and by wealth (%s, ...).",
		sum, total, len(n), byTrade, sum-byTrade, strings.Join(parts, ", "))
}

const (
	merchantMarine = "merchant_marine"
	// portLevels: levels supplyShips fills a port up to (vanilla's usual most).
	portLevels = 5
)

// supplyShips gives countries whose ports can't supply their new trade centers
// with merchant ships the port levels they lack, in the states whose port they
// hold, the largest first. The 1836 ports are in the states that had the 1836
// trade centers, so without this Korea has 11 trade centers and one port.
func (c *converter) supplyShips(gen econ) {
	center, port := c.tech.PMs["pm_trade_center_trade_quantity_normal"], c.tech.PMs["pm_basic_port"]
	if center == nil || port == nil || center.In[merchantMarine] <= 0 || port.Out[merchantMarine] <= 0 {
		return
	}
	perPort := port.Out[merchantMarine] / center.In[merchantMarine] // trade centers one port level supplies
	centers := map[string]int{}
	for _, owners := range gen {
		for o, bs := range owners {
			centers[o] += bs[vicTradeCenter]
		}
	}
	ports, at := map[string]int{}, map[subKey]int{}
	for st, owners := range c.w.Buildings {
		for o, bs := range owners {
			for _, b := range bs {
				if t, lv := buildingLevels(b); t == "building_port" {
					ports[o] += lv
					at[subKey{st, o}] += lv
				}
			}
		}
	}
	added, countries := 0, 0
	for _, o := range sortedKeys(centers) {
		cc := c.w.Countries[o]
		lack := int(math.Ceil(float64(centers[o])/perPort)) - ports[o]
		if cc == nil || centers[o] == 0 || lack <= 0 {
			continue
		}
		if req := c.tech.BuildingReq["building_port"]; len(req) > 0 && !anyTech(c.techsOf(cc), req) {
			continue
		}
		people := map[string]float64{}
		for _, st := range sortedKeys(c.w.Regions) {
			if c.holdsPort(st, o) && c.touchesSea(st, o) {
				people[st] = float64(c.w.Regions[st][o].Total)
			}
		}
		more := map[string]int{}
		fill(lack, people, func(st string) int { return portLevels - at[subKey{st, o}] - more[st] }, func(st string, lv int) { more[st] += lv })
		if len(more) == 0 {
			continue
		}
		countries++
		for _, st := range sortedKeys(more) {
			if c.w.Buildings[st] == nil {
				c.w.Buildings[st] = map[string][]*buildingOut{}
			}
			c.w.Buildings[st][o] = append(c.w.Buildings[st][o], &buildingOut{c.econBuilding("building_port", st, o, more[st])})
			added += more[st]
			c.report("trade    %-4s +%d port levels in %s for the ships of its trade centers", o, more[st], st)
		}
	}
	if added > 0 {
		c.logf("Trade centers: %d port levels added in %d countries whose ports could not supply their trade centers with ships.", added, countries)
	}
}
