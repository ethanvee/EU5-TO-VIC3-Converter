package convert

import (
	"fmt"
	"sort"
	"strings"

	"eu5tovic3/pdx"
)

// Markets. A Victoria 3 country and its subjects share one market, but a state
// only takes part in it when it is connected to the market capital: over the
// market's own land, or by ports on both sides. A state that is cut off gets
// nothing from the market and its trade centers stand idle.
//
// In vanilla 1836 only 28 countries have such states, all of them small ones.
// EU5's borders are less tidy: in a test game 136 countries had them, and
// England lost its whole market. Its EU5 capital was Carmarthen, a corner of
// Wales without a port behind an independent Welsh principality. So England's
// mills had no sulfur, its offices no paper and its 11 trade centers no trade,
// and it was bankrupt after five years. That is why:
//
//   - a country whose capital lies apart from its richest land gets its market
//     capital there, as vanilla does for China, the United States and Oman.
//     The capital itself stays where EU5 has it. Wealth is EU5's (wealth.go),
//     which is what the industries and trade centers follow;
//   - every separate coast gets a port (connectPorts);
//   - trade centers only go where they can trade (tradeCenters). A landlocked
//     country that traded in EU5 may use the ports of a neighbour, as
//     Switzerland and six others may in vanilla (transitRights).

const (
	// marketGain: the market capital leaves the capital's land when this many
	// times the wealth is connected to it elsewhere, or when the land around
	// the capital has less than smallPiece of the wealth of the country's
	// richest land, which then would depend on shipping lanes.
	marketGain, smallPiece = 1.5, 0.1
	// portPeople: a separate coast with fewer people gets no port. The smallest
	// kind of port gives work to 100.
	portPeople = 2000
	port       = "building_port"
	anchorage  = "pm_anchorage"
)

// marketLand is how the state parts of the world hang together.
type marketLand struct {
	market map[string]string // country -> owner of the market it is in
	piece  map[subKey]subKey // state part -> first part of the land it is joined to within its market
	people map[subKey]int    // piece -> people
	coast  map[subKey]bool   // piece -> a port can stand on it
	center map[string]subKey // market owner -> piece with its market capital
	// through: landlocked market -> country whose ports it trades through
	through map[string]string
	// noHarbour are the ports connectPorts put outside the state's harbour
	// province: goods can use them, fleets have no travel position there
	noHarbour map[subKey]bool
}

// markets tells whose market a country is in: subjects are in the market of
// their overlord.
func (c *converter) markets() func(string) string {
	over := c.overlords()
	return func(o string) string {
		for i := 0; over[o] != "" && i < 10; i++ {
			o = over[o]
		}
		return o
	}
}

// joinMarkets works out the pieces of land of every market and moves the market
// capitals that lie apart.
func (c *converter) joinMarkets() {
	if len(c.adj) == 0 {
		return
	}
	market := c.markets()
	m := &marketLand{market: map[string]string{}, people: map[subKey]int{}, coast: map[subKey]bool{}, center: map[string]subKey{},
		through: map[string]string{}, noHarbour: map[subKey]bool{}}
	for o := range c.w.Countries {
		m.market[o] = market(o)
	}
	m.piece = c.pieces(func(a, b string) bool { return m.market[a] == m.market[b] })
	wealth, _ := c.wealthScores()
	if len(wealth) == 0 { // no wealth in the save: go by people
		for k := range m.piece {
			wealth[k] = float64(c.w.Regions[k.st][k.o].Total)
		}
	}
	own := map[string][]subKey{}  // country -> its incorporated state parts
	rich := map[subKey]float64{}  // piece -> wealth
	heart := map[subKey]float64{} // piece -> wealth in the incorporated states of the market's owner
	world := map[string]float64{} // market owner -> wealth of its market
	for _, k := range sortedSubKeys(m.piece) {
		p, r := m.piece[k], c.w.Regions[k.st][k.o]
		m.people[p] += r.Total
		rich[p] += wealth[k]
		world[m.market[k.o]] += wealth[k]
		if !r.Unincorporated {
			own[k.o] = append(own[k.o], k)
			if m.market[k.o] == k.o {
				heart[p] += wealth[k]
			}
		}
		if c.canPort(k) {
			m.coast[p] = true
		}
	}
	bySea := map[string]float64{} // market owner -> wealth of the pieces that can have a port
	for _, p := range sortedSubKeys(m.coast) {
		bySea[m.market[p.o]] += rich[p]
	}
	var moved []string
	for _, o := range sortedKeys(c.w.Countries) {
		cc := c.w.Countries[o]
		if m.market[o] != o || cc.Type == "decentralized" || c.w.Regions[cc.Capital][o] == nil {
			continue
		}
		home := m.piece[subKey{cc.Capital, o}]
		m.center[o] = home
		if cc.Kind == "vanilla" { // it keeps vanilla's own history
			continue
		}
		// wealth in the market if its capital is on piece p
		reach := func(p subKey) float64 {
			if m.coast[p] {
				return bySea[o]
			}
			return rich[p]
		}
		best := home
		for _, k := range own[o] {
			if p := m.piece[k]; reach(p) > reach(best) || reach(p) == reach(best) && heart[p] > heart[best] {
				best = p
			}
		}
		if best == home || reach(best) < marketGain*reach(home) && heart[home] >= smallPiece*heart[best] {
			continue
		}
		at, most := "", 0.0
		for _, k := range own[o] {
			if m.piece[k] == best && (!m.coast[best] || c.canPort(k)) && wealth[k] > most {
				at, most = k.st, wealth[k]
			}
		}
		if at == "" {
			continue
		}
		cc.MarketCapital = at
		m.center[o] = best
		moved = append(moved, fmt.Sprintf("%s %s", o, at))
		c.report("market   %-4s market capital %s: %.0f%% of its market's wealth can be connected to it, %.0f%% to the capital %s (its own wealth on the land around: %.0f%% and %.0f%%)",
			o, at, 100*reach(best)/world[o], 100*reach(home)/world[o], cc.Capital, 100*heart[best]/world[o], 100*heart[home]/world[o])
	}
	c.lands = m
	if len(moved) > 0 {
		c.logf("Markets: %d countries get their market capital apart from their capital, which is cut off from most of their wealth: %s.", len(moved), strings.Join(moved, ", "))
	}
}

// pieces joins the state parts that touch each other and belong together. Each
// part leads to the first part (by name) of its piece.
func (c *converter) pieces(together func(a, b string) bool) map[subKey]subKey {
	up := map[subKey]subKey{}
	for st, owners := range c.w.Regions {
		for o := range owners {
			up[subKey{st, o}] = subKey{st, o}
		}
	}
	first := func(k subKey) subKey {
		for up[k] != k {
			up[k] = up[up[k]]
			k = up[k]
		}
		return k
	}
	for p, next := range c.adj {
		a := subKey{c.g.ProvinceState[p], c.w.ProvOwner[p]}
		if _, ok := up[a]; !ok {
			continue
		}
		for _, q := range next {
			b := subKey{c.g.ProvinceState[q], c.w.ProvOwner[q]}
			if _, ok := up[b]; !ok || a == b || !together(a.o, b.o) {
				continue
			}
			x, y := first(a), first(b)
			if y.st < x.st || y.st == x.st && y.o < x.o {
				x, y = y, x
			}
			up[y] = x
		}
	}
	out := map[subKey]subKey{}
	for k := range up {
		out[k] = first(k)
	}
	return out
}

// canPort: a port can stand in every part of a state that borders the sea, also
// when the state's harbour belongs to someone else.
func (c *converter) canPort(k subKey) bool {
	cc := c.w.Countries[k.o]
	if cc == nil || cc.Type == "decentralized" || !c.touchesSea(k.st, k.o) {
		return false
	}
	req := c.tech.BuildingReq[port]
	return len(req) == 0 || anyTech(c.techsOf(cc), req)
}

// linked says whether a state part takes part in its market.
func (c *converter) linked(k subKey) bool {
	m := c.lands
	if m == nil {
		return true
	}
	center, ok := m.center[m.market[k.o]]
	p := m.piece[k]
	return ok && (p == center || m.coast[p] && m.coast[center])
}

// reachesWorld says whether a state part can trade with other markets.
func (c *converter) reachesWorld(k subKey) bool {
	m := c.lands
	if m == nil {
		return true
	}
	o := m.market[k.o]
	return c.linked(k) && (m.coast[m.center[o]] || m.through[o] != "")
}

// connectPorts gives every separate coast without a port one level: in the
// state with the harbour if the country holds one, else with the most people.
func (c *converter) connectPorts() int {
	m := c.lands
	if m == nil {
		return 0
	}
	has := map[subKey]bool{}
	for st, owners := range c.w.Buildings {
		for o, bs := range owners {
			for _, b := range bs {
				if t, _ := buildingLevels(b); t == port && c.touchesSea(st, o) {
					has[m.piece[subKey{st, o}]] = true
				}
			}
		}
	}
	at := map[subKey]subKey{}
	for _, k := range sortedSubKeys(m.piece) {
		p := m.piece[k]
		if has[p] || m.people[p] < portPeople || !c.canPort(k) {
			continue
		}
		b, ok := at[p]
		if !ok {
			at[p] = k
			continue
		}
		harbour, old := c.holdsPort(k.st, k.o), c.holdsPort(b.st, b.o)
		if harbour && !old || harbour == old && c.w.Regions[k.st][k.o].Total > c.w.Regions[b.st][b.o].Total {
			at[p] = k
		}
	}
	for _, p := range sortedSubKeys(at) {
		k := at[p]
		c.addPort(k, 1, anchorage)
		m.noHarbour[k] = !c.holdsPort(k.st, k.o)
		c.report("market   %-4s port in %s: it connects %d people to the market of %s", k.o, k.st, m.people[p], m.market[k.o])
	}
	return len(at)
}

// addPort adds levels of a port that starts on a production method.
func (c *converter) addPort(k subKey, levels int, method string) {
	n := c.econBuilding(port, k.st, k.o, levels)
	setMethod(n, method)
	if c.w.Buildings[k.st] == nil {
		c.w.Buildings[k.st] = map[string][]*buildingOut{}
	}
	c.w.Buildings[k.st][k.o] = append(c.w.Buildings[k.st][k.o], &buildingOut{n})
}

// setMethod starts a building with one production method group on method.
func setMethod(n *pdx.Node, method string) {
	const key = "activate_production_methods"
	m := n.Get(key)
	if m == nil {
		m = &pdx.Node{Key: key, Op: "=", IsBlock: true}
		n.Children = append(n.Children, m)
	}
	m.Children = []*pdx.Node{{Value: method}}
}

// transitRights finds a neighbour with ports for the landlocked markets that
// traded in EU5: a friend if there is one, else the one with the longest
// border, and one it made peace with only just if there is no other. trade is
// what each country traded in EU5.
func (c *converter) transitRights(trade map[string]float64) {
	m := c.lands
	if m == nil || c.opt.StartingTrade == "off" {
		return
	}
	trades := map[string]bool{}
	for o, t := range trade {
		if t > 0 {
			trades[m.market[o]] = true
		}
	}
	const treaties = "international_relations"
	border := map[string]map[string]int{}
	for p, next := range c.adj {
		o := c.w.ProvOwner[p]
		center, ok := m.center[o]
		if !ok || m.coast[center] || !trades[o] || m.piece[subKey{c.g.ProvinceState[p], o}] != center || c.closed(o) || !c.techsOf(c.w.Countries[o])[treaties] {
			continue
		}
		for _, q := range next {
			n := c.w.ProvOwner[q]
			if at, ok := m.center[n]; !ok || n == o || !m.coast[at] || !c.linked(subKey{c.g.ProvinceState[q], n}) {
				continue
			}
			if border[o] == nil {
				border[o] = map[string]int{}
			}
			border[o][n]++
		}
	}
	const first = 1000000 // more than any border has provinces
	liked, rival := map[[2]string]int{}, map[[2]string]bool{}
	for _, p := range c.w.Pacts {
		for _, k := range [][2]string{{p.First, p.Second}, {p.Second, p.First}} {
			switch p.Type {
			case "alliance", "friendship", "defensive_pact":
				liked[k] += first
			case "truce":
				liked[k] -= first
			case "rivalry", "embargo":
				rival[k] = true
			}
		}
	}
	for o, ns := range border {
		best, score := "", 0
		for _, n := range sortedKeys(ns) {
			s := ns[n] + liked[[2]string{o, n}]
			if c.w.Relation(o, n) <= -50 { // enemies
				s -= first
			}
			if (best == "" || s > score) && !rival[[2]string{o, n}] && !c.closed(n) && c.techsOf(c.w.Countries[n])[treaties] {
				best, score = n, s
			}
		}
		if best != "" {
			m.through[o] = best
		}
	}
}

// closed: a country that doesn't trade lets nobody trade through its ports.
func (c *converter) closed(o string) bool {
	for _, l := range c.w.Countries[o].Laws {
		if l == "law_isolationism" || l == "law_canton_system" || l == "law_sakoku" {
			return true
		}
	}
	return false
}

// keepTransit writes down the treaties of the markets that got trade centers.
func (c *converter) keepTransit(centers map[subKey]int) {
	m := c.lands
	if m == nil || len(m.through) == 0 {
		return
	}
	levels := map[string]int{}
	for k, lv := range centers {
		levels[m.market[k.o]] += lv
	}
	var parts []string
	for _, o := range sortedKeys(m.through) {
		n := m.through[o]
		if levels[o] == 0 {
			delete(m.through, o)
			continue
		}
		c.w.Transit = append(c.w.Transit, Pact{First: n, Second: o, Type: "transit"})
		c.report("trade    %-4s %d trade center levels trade through the ports of %s (transit rights)", o, levels[o], n)
		parts = append(parts, o+" through "+n)
	}
	sort.Strings(parts)
	if len(parts) > 0 {
		c.logf("Trade centers: %d landlocked countries start with the right to trade through a neighbour's ports: %s.", len(parts), strings.Join(parts, ", "))
	}
}
