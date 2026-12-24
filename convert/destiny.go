package convert

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Destiny is the country that takes the place of the United States in North
// America, with the land its events are about (HistoricalEvents = adapted).
type Destiny struct {
	Country  string
	People   string   // its main culture
	From     string   // where most of its people live: "west" (the Pacific coast), "canada" or "east" (all others)
	Frontier []string // what Manifest Destiny claims: the land next to its own ...
	Beyond   []string // ... and what lies behind it
	Regions  []string // the strategic regions of that land
	Focus    string   // the strategic region its computer player looks at first (the Monroe Doctrine)
	ForSale  []string // the land of the Louisiana Purchase
	Route    []string // the railway from coast to coast, from west to east (nil = the normal game's)
}

// northernAmerica is what is now the United States and Canada.
var northernAmerica = []string{"region_pacific_coast", "region_great_plains", "region_atlantic_coast", "region_canada"}

// destinyPeople: smaller countries don't take the place of the United States.
const destinyPeople = 1000000

// The land of Manifest Destiny. In the normal game the United States come from
// the east: they claim the Great Plains and the Southwest up to the Pacific. A
// country that comes from the Pacific has that coast already, so it looks the
// other way, to the Mississippi. In Canada it is the prairies and the coast
// behind the mountains.
var (
	greatPlains = []string{"STATE_MONTANA", "STATE_WYOMING", "STATE_COLORADO", "STATE_NORTH_DAKOTA", "STATE_SOUTH_DAKOTA", "STATE_NEBRASKA", "STATE_KANSAS", "STATE_OKLAHOMA"}
	destinyLand = map[string][2][]string{
		"east": {greatPlains, {"STATE_CALIFORNIA", "STATE_NEVADA", "STATE_UTAH", "STATE_ARIZONA", "STATE_NEW_MEXICO", "STATE_TEXAS"}},
		"west": {slices.Concat([]string{"STATE_CALIFORNIA", "STATE_OREGON", "STATE_WASHINGTON", "STATE_IDAHO", "STATE_NEVADA", "STATE_UTAH", "STATE_ARIZONA", "STATE_NEW_MEXICO"}, greatPlains),
			{"STATE_MINNESOTA", "STATE_IOWA", "STATE_MISSOURI", "STATE_ARKANSAS", "STATE_LOUISIANA", "STATE_TEXAS"}},
		"canada": {{"STATE_MANITOBA", "STATE_SASKATCHEWAN", "STATE_ALBERTA"}, {"STATE_BRITISH_COLUMBIA", "STATE_WASHINGTON", "STATE_OREGON", "STATE_IDAHO"}},
	}
	// louisiana is the land that France sold in 1803
	louisiana = slices.Concat([]string{"STATE_LOUISIANA", "STATE_ARKANSAS", "STATE_MISSOURI", "STATE_IOWA", "STATE_MINNESOTA"}, greatPlains)
)

// destiny finds the country that takes the place of the United States: the
// biggest independent one with its capital in what is now the United States and
// Canada. Countries whose main culture is Native American have Turtle Island.
func (c *converter) destiny() (*Destiny, string) {
	people := c.countryPeople()
	tag := c.biggest(func(_ string, cc *Country) bool {
		return slices.Contains(northernAmerica, c.g.StrategicOf[cc.Capital]) && len(cc.Cultures) > 0 && !c.nativeCulture(cc.Cultures[0])
	})
	if people[tag] < destinyPeople {
		why := "no independent country in what is now the United States and Canada, apart from the Native nations"
		if tag != "" {
			why = fmt.Sprintf("%s (%s) is the biggest independent country there apart from the Native nations, but it has only %.2fM people", c.w.Countries[tag].Name, tag, float64(people[tag])/1e6)
		}
		return nil, why
	}
	cc := c.w.Countries[tag]
	d := &Destiny{Country: tag, People: cc.Cultures[0], From: "east"}
	lives := map[string]int{}
	for st, regs := range c.w.Regions {
		if r := regs[tag]; r != nil {
			for _, p := range r.Pops {
				lives[c.g.StrategicOf[st]] += p.Size
			}
		}
	}
	switch most(lives) {
	case "region_pacific_coast":
		d.From = "west"
	case "region_canada":
		d.From = "canada"
	}
	land := destinyLand[d.From]
	d.Frontier, d.Beyond = c.heldByOthers(land[0], tag), c.heldByOthers(land[1], tag)
	regions, focus := map[string]int{}, map[string]int{}
	for _, st := range slices.Concat(d.Frontier, d.Beyond) {
		regions[c.g.StrategicOf[st]]++
	}
	for _, st := range d.goal() {
		focus[c.g.StrategicOf[st]]++
	}
	d.Regions, d.Focus = sortedKeys(regions), most(focus)
	for _, st := range louisiana {
		if c.g.States[st] != nil {
			d.ForSale = append(d.ForSale, st)
		}
	}
	d.Route = c.railway(tag)
	why := fmt.Sprintf("%s (%s) takes the place of the United States, with %.1fM people the biggest independent country there apart from the Native nations; ", cc.Name, tag, float64(people[tag])/1e6)
	switch {
	case len(d.goal()) == 0:
		why += "it holds all the land already"
	case len(d.Frontier) == 0 || len(d.Beyond) == 0:
		why += "it can claim " + stateNames(d.goal())
	default:
		why += "it can claim " + stateNames(d.Frontier) + "; and beyond them " + stateNames(d.Beyond)
	}
	return d, why
}

// goal is the land the country goes for in the end.
func (d *Destiny) goal() []string {
	if len(d.Beyond) > 0 {
		return d.Beyond
	}
	return d.Frontier
}

// Plains: others hold part of the Great Plains, so the first step is about them.
func (d *Destiny) Plains() bool {
	return slices.ContainsFunc(d.Frontier, func(st string) bool { return slices.Contains(greatPlains, st) })
}

// heldByOthers are the states of which the country and its subjects don't hold
// every part.
func (c *converter) heldByOthers(states []string, tag string) []string {
	top := c.markets()
	var out []string
	for _, st := range states {
		for o := range c.w.Regions[st] {
			if top(o) != tag {
				out = append(out, st)
				break
			}
		}
	}
	return out
}

// landSeller is the power from overseas that holds most of the land of the
// Louisiana Purchase at the start, itself or through its subjects ("" = none).
func (c *converter) landSeller(d *Destiny) (seller string, people int) {
	top, n := c.markets(), map[string]int{}
	for _, st := range d.ForSale {
		for o, r := range c.w.Regions[st] {
			cc := c.w.Countries[top(o)]
			if cc == nil {
				continue
			}
			if k := c.continentOf[cc.Capital]; k == "north_america" || k == "south_america" {
				continue
			}
			for _, p := range r.Pops {
				n[top(o)] += p.Size
			}
		}
	}
	seller = most(n)
	return seller, n[seller]
}

// purchaseNote says what the Louisiana Purchase looks like at the start.
func (c *converter) purchaseNote(d *Destiny) string {
	name := c.w.Countries[d.Country].Name
	if t, n := c.landSeller(d); t != "" {
		return fmt.Sprintf("%s can offer money for the colonies on the Mississippi and the Great Plains; most of them belong to %s (%s, %.2fM people)", name, c.w.Countries[t].Name, t, float64(n)/1e6)
	}
	return name + " can offer money for colonies on the Mississippi and the Great Plains, but no power from overseas has any there at the start"
}

// oceanOf are the seas in front of the coasts a railway can end at. Hudson Bay
// is frozen for much of the year; Alaska and Newfoundland lie apart.
var oceanOf = map[string]string{
	"STATE_PACIFIC_SEABOARD": "west", "STATE_INSIDE_PASSAGE": "west",
	"STATE_GULF_OF_MEXICO": "east", "STATE_SOUTH_ATLANTIC_COAST": "east", "STATE_MID_ATLANTIC_COAST": "east",
	"STATE_NORTHEAST_ATLANTIC_COAST": "east", "STATE_GULF_OF_SAINT_LAWRENCE": "east",
}

// railway is the route of a railway from the Pacific to the Atlantic or the Gulf
// of Mexico, through the country's capital and as far as possible over its own
// land: the states from west to east, nil when there is no way.
//
// In the normal game it runs from Nebraska to California, for a country that
// holds New York. That is the way from the east; here every country gets the way
// that suits its own land. It stays out of Canada, which has the Canadian
// Pacific, so a country with its capital there gets none.
func (c *converter) railway(tag string) []string {
	next := map[string]map[string]bool{}
	south := func(st string) bool {
		r := c.g.StrategicOf[st]
		return r != "region_canada" && slices.Contains(northernAmerica, r)
	}
	for p, qs := range c.adj {
		a := c.g.ProvinceState[p]
		if !south(a) {
			continue
		}
		for _, q := range qs {
			b := c.g.ProvinceState[q]
			if b == a || !south(b) {
				continue
			}
			for _, x := range [][2]string{{a, b}, {b, a}} {
				if next[x[0]] == nil {
					next[x[0]] = map[string]bool{}
				}
				next[x[0]][x[1]] = true
			}
		}
	}
	// a state costs 2 when it is the country's, up to 4 when it is someone
	// else's, and 2 more when the railway ends there and the coast isn't its own
	cost := func(st string) float64 {
		all, own := 0, 0
		for o, r := range c.w.Regions[st] {
			all += len(r.Provinces)
			if o == tag {
				own += len(r.Provinces)
			}
		}
		if all == 0 {
			return 4
		}
		return 4 - 2*float64(own)/float64(all)
	}
	home := c.w.Countries[tag].Capital
	dist, from, done := map[string]float64{home: 0}, map[string]string{}, map[string]bool{}
	for {
		at := ""
		for _, st := range sortedKeys(dist) {
			if !done[st] && (at == "" || dist[st] < dist[at]) {
				at = st
			}
		}
		if at == "" {
			break
		}
		done[at] = true
		for _, st := range sortedKeys(next[at]) {
			if d, old := dist[at]+cost(st), dist[st]; !done[st] && (from[st] == "" && st != home || d < old) {
				dist[st], from[st] = d, at
			}
		}
	}
	// the way from the capital to the coast on that side, the capital first
	to := func(side string) []string {
		end, least := "", math.Inf(1)
		for _, st := range sortedKeys(dist) {
			if s := c.g.States[st]; s == nil || oceanOf[c.g.Seas[s.Node.Str("naval_exit_id", "")]] != side {
				continue
			}
			d := dist[st]
			if !c.touchesSea(st, tag) {
				d += 2
			}
			if d < least {
				end, least = st, d
			}
		}
		if end == "" {
			return nil
		}
		way := []string{end}
		for end != home {
			end = from[end]
			way = append(way, end)
		}
		slices.Reverse(way)
		return way
	}
	west, east := to("west"), to("east")
	if west == nil || east == nil {
		return nil
	}
	slices.Reverse(west)
	for _, st := range east {
		if !slices.Contains(west, st) {
			west = append(west, st)
		}
	}
	return west
}

// stateNames are the names of states for the report.
func stateNames(states []string) string {
	var l []string
	for _, st := range states {
		l = append(l, prettify(strings.ToLower(strings.TrimPrefix(st, "STATE_"))))
	}
	return strings.Join(l, ", ")
}
