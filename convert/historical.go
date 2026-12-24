package convert

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"eu5tovic3/v3"
)

// HistoricalEvents = adapted (the default): Victoria 3's historical events can
// happen in the converted world, wherever it has suitable countries for them.
//
// The normal game ties them to its own 1836: to tags (the American Civil War
// belongs to c:USA), to its own cultures (German unification asks for
// north_german or south_german) and to the 1836 history files, which start the
// slavery debate of the United States. In a converted world none of that is
// there, so nothing happens. Each chain below looks for countries that can take
// the parts; where there are none, it stays as it is and never starts.
//
//   - German and Italian unification: cultures from EU5 count as the Victoria 3
//     culture they are closest to, in the events, the national movements and the
//     plans of computer countries. Minor powers may lead when no German country
//     is a major power. A small country on the tag of a nation it holds little
//     of ("Italy" in Lombardy only) gets a tag of its own, so that the nation can
//     still be formed.
//   - The American Civil War: the biggest independent country of the Americas
//     with slaves in some of its states and none in others starts with the
//     slavery debate, and with the United States' slavery law. States that
//     leave it form a country with its cultures.
//   - The Opium Wars: the biggest country whose people are obsessed with opium
//     can ban it as well when it is a recognized power. It starts with buying
//     much of its opium from a great power that isn't its friend, as China did
//     from Britain (opium.go). The game goes on to decide whether that power
//     dares to go to war over a ban.
//   - The Heavenly Kingdom (the Taiping rebellion): the biggest country of the
//     Chinese. Missionaries come from any Christian great power, with the faith
//     most Christian countries have. Their cult grows on unrest, and on
//     droughts, floods and epidemics that get no relief.
//   - Turtle Island, the union of the Native nations of North America: only for
//     countries whose main culture is Native American. The normal game asks for
//     any such primary culture, and EU5's accepted cultures are primary cultures
//     too. In two test games a Korean and a Dutch colony became Turtle Island,
//     and the Korean one annexed a French colony without a war.
//   - Manifest Destiny, the Monroe Doctrine, the Louisiana Purchase and the
//     railway from coast to coast: the biggest independent country of what is now
//     the United States and Canada that isn't a Native nation (destiny.go). What
//     it claims depends on where it comes from. The purchase is new, because
//     1803 is before Victoria 3 begins: the country offers money for colonies on
//     the Mississippi and the Great Plains, and their owner can refuse.
//
// The output package makes the changes in copies of the installed game's files.
//
// HistoricalEvents = vanilla leaves the events as they are in the normal game.

// Events is what the mod changes for Victoria 3's historical events (nil =
// nothing).
type Events struct {
	Kin          map[string][]string // vanilla culture -> the converted cultures that count as it
	Unifications []*Unification
	CivilWar     *CivilWar
	OpiumWars    *OpiumWars
	Heaven       *HeavenlyKingdom
	Native       *NativeNations
	Destiny      *Destiny
}

// Unification is a nation that several countries could unite.
type Unification struct {
	Tag, Name string
	Cultures  []string // Victoria 3's cultures of the nation
	Countries []string // the independent countries with such a culture and their capital there, most people first
	// DanishSchleswig: Denmark or a subject of it holds land in
	// Schleswig-Holstein, which the German countries want first
	DanishSchleswig bool
}

// Unification is the one of a nation, nil when it has no candidates.
func (ev *Events) Unification(tag string) *Unification {
	for _, u := range ev.Unifications {
		if u.Tag == tag {
			return u
		}
	}
	return nil
}

// CivilWar is the country that takes the part of the United States in the
// American Civil War.
type CivilWar struct {
	Country string
	People  string // the culture of most of its citizens
	Slaves  string // the culture of most of its slaves
	Seat    string // its capital
	Capital string // of the slave states, should they leave
}

// OpiumWars is the country that takes China's part in the Opium Wars.
type OpiumWars struct {
	Country    string
	Recognized bool   // the normal game only has unrecognized countries do this
	Seller     string // the great power that sells it opium at the start ("" = none)
}

// HeavenlyKingdom is the country that takes China's part in the Taiping
// rebellion.
type HeavenlyKingdom struct {
	Country string
	Court   string // the culture of its rulers, in the place of the Manchu
	Faith   string // of most of its people, in the place of Confucianism
	Mission string // of the missionaries and the rebels, in the place of Protestantism
}

// NativeNations are the countries that can unite into Turtle Island: those with
// only Native American primary cultures, and these.
type NativeNations struct {
	Mixed []string // the main culture is Native American, but others are primary cultures as well
}

// eventTags are the tags of countries that only events create. No converted
// country gets them.
var eventTags = []string{"CSA", "FSA", "TPG"}

// The Opium Wars are for countries with more people than this (as in the game);
// the Heavenly Kingdom rises when its cult is in this many states.
const (
	opiumPeople  = 5000000
	heavenStates = 4
)

// A country has a slavery debate when this share of its people are slaves, and
// this many of its states are slave states (with that share of slaves) and free
// ones (without any).
const (
	debateSlaves = 0.01
	debateStates = 3
)

// unifications are the nations whose unification the game drives with events.
var unifications = []struct{ tag, name string }{{"GER", "Germany"}, {"ITA", "Italy"}}

// tagShare: a country may use the tag of a major nation (Germany, Italy,
// Scandinavia, ...) when it holds this part of the land needed to form it.
const tagShare = 0.5

// adaptEvents says whether the historical events are adapted.
func (c *converter) adaptEvents() bool { return c.opt.HistoricalEvents != "vanilla" }

// majorNations are the nations with a unification of their own, by tag.
func (c *converter) majorNations() map[string]*v3.Formation {
	if c.nations == nil {
		c.nations = map[string]*v3.Formation{}
		_, byFile := c.g.FormationFiles()
		for _, ns := range byFile {
			for _, n := range ns {
				if n.Major && len(n.States) > 0 {
					c.nations[n.Tag] = n
				}
			}
		}
	}
	return c.nations
}

// keepsNationFree says whether an EU5 country should leave the tag of a major
// nation alone, because it holds too little of it: on that tag nobody could
// form the nation any more.
func (c *converter) keepsNationFree(tag string, holds func(state string) bool) bool {
	if !c.adaptEvents() || c.opt.FormableCountries == "vanilla" {
		return false
	}
	n := c.majorNations()[tag]
	if n == nil {
		return false
	}
	held := 0
	for _, st := range n.States {
		if holds(st) {
			held++
		}
	}
	return float64(held) < tagShare*n.Fraction*float64(len(n.States))
}

// historicalEvents looks for countries that can take the parts in Victoria 3's
// historical events.
func (c *converter) historicalEvents() {
	if !c.adaptEvents() {
		return
	}
	ev := &Events{Kin: c.kinCultures()}
	var on, off []string
	note := func(what, why string, ok bool) {
		if ok {
			on = append(on, what)
		} else {
			off = append(off, what+" ("+why+")")
		}
		c.report("historical event %s: %s", what, why)
	}
	for _, u := range unifications {
		un, why := c.unification(u.tag, u.name, ev.Kin)
		if un != nil {
			ev.Unifications = append(ev.Unifications, un)
		}
		note("unification of "+u.name, why, un != nil)
	}
	war, why := c.civilWar()
	ev.CivilWar = war
	note("the American Civil War", why, war != nil)
	if war != nil {
		c.legacySlavery(c.w.Countries[war.Country])
	}
	ev.OpiumWars, why = c.opiumWars()
	note("the Opium Wars", why, ev.OpiumWars != nil)
	ev.Heaven, why = c.heavenlyKingdom(ev.Kin)
	note("the Heavenly Kingdom", why, ev.Heaven != nil)
	var unite bool
	ev.Native, why, unite = c.nativeNations()
	note("Turtle Island", why, unite)
	ev.Destiny, why = c.destiny()
	note("Manifest Destiny", why, ev.Destiny != nil)
	if d := ev.Destiny; d != nil {
		note("the Louisiana Purchase", c.purchaseNote(d), true)
		why = "as in the normal game, from Nebraska to California"
		if d.Route != nil {
			why = stateNames(d.Route)
		}
		note("the railway from coast to coast", why, true)
	}
	c.w.Events = ev
	c.logf("HistoricalEvents = adapted: %s. Without suitable countries: %s.", listOr(on, "none"), listOr(off, "none"))
}

func listOr(l []string, none string) string {
	if len(l) == 0 {
		return none
	}
	return strings.Join(l, "; ")
}

// unification finds the countries that could unite a nation; nil and the
// reason when fewer than two could.
func (c *converter) unification(tag, name string, kin map[string][]string) (*Unification, string) {
	n := c.majorNations()[tag]
	if n == nil {
		return nil, "the game has no such nation"
	}
	if cc := c.w.Countries[tag]; cc != nil {
		return nil, fmt.Sprintf("%s holds the tag already", cc.Name)
	}
	if c.w.Formables == nil {
		return nil, "needs FormableCountries = eu5"
	}
	cults := map[string]bool{}
	for _, cu := range n.Cultures {
		cults[cu] = true
		for _, k := range kin[cu] {
			cults[k] = true
		}
	}
	states := map[string]bool{}
	for _, st := range n.States {
		states[st] = true
	}
	people, over := c.countryPeople(), c.overlords()
	u := &Unification{Tag: tag, Name: name, Cultures: n.Cultures}
	for t, cc := range c.w.Countries {
		if people[t] == 0 || cc.Type == "decentralized" || !states[cc.Capital] || over[t] != "" {
			continue
		}
		if slices.ContainsFunc(cc.Cultures, func(cu string) bool { return cults[cu] }) {
			u.Countries = append(u.Countries, t)
		}
	}
	sort.Slice(u.Countries, func(i, j int) bool {
		a, b := u.Countries[i], u.Countries[j]
		if people[a] != people[b] {
			return people[a] > people[b]
		}
		return a < b
	})
	if len(u.Countries) < 2 {
		return nil, fmt.Sprintf("%d independent countries have its culture and their capital there", len(u.Countries))
	}
	for t := range c.w.Regions["STATE_SCHLESWIG_HOLSTEIN"] {
		if t == "DEN" || over[t] == "DEN" {
			u.DanishSchleswig = true
		}
	}
	var top []string
	for i, t := range u.Countries {
		if i == 3 {
			break
		}
		top = append(top, fmt.Sprintf("%s (%s, %.1fM)", c.w.Countries[t].Name, t, float64(people[t])/1e6))
	}
	return u, fmt.Sprintf("%d independent countries could unite it, the biggest are %s", len(u.Countries), strings.Join(top, ", "))
}

// civilWar finds the country for the American Civil War.
func (c *converter) civilWar() (*CivilWar, string) {
	over, people := c.overlords(), c.countryPeople()
	var best *CivilWar
	var why string
	for _, tag := range sortedKeys(c.w.Countries) {
		cc := c.w.Countries[tag]
		if k := c.continentOf[cc.Capital]; people[tag] == 0 || cc.Type == "decentralized" || over[tag] != "" || (k != "north_america" && k != "south_america") {
			continue
		}
		if !slices.ContainsFunc(cc.Laws, func(l string) bool { return l == "law_slave_trade" || l == "law_legacy_slavery" }) {
			continue
		}
		slaves, citizens, bySlaves := 0, map[string]int{}, map[string]int{}
		free, slave, capital := 0, 0, ""
		in := map[string]int{}
		for st, regs := range c.w.Regions {
			r := regs[tag]
			if r == nil {
				continue
			}
			all, here := 0, 0
			for _, p := range r.Pops {
				all += p.Size
				if p.Slaves {
					here += p.Size
					bySlaves[p.Culture] += p.Size
				} else if slices.Contains(cc.Cultures, p.Culture) {
					citizens[p.Culture] += p.Size
				}
			}
			slaves += here
			switch {
			case all == 0:
			case here == 0:
				free++
			case float64(here) >= debateSlaves*float64(all):
				slave++
				if in[st] = all; st != cc.Capital && !r.Unincorporated && (capital == "" || all > in[capital] || all == in[capital] && st < capital) {
					capital = st
				}
			}
		}
		if float64(slaves) < debateSlaves*float64(people[tag]) || slave < debateStates || free < debateStates || capital == "" || len(citizens) == 0 {
			continue
		}
		if best != nil && people[best.Country] >= people[tag] {
			continue
		}
		best = &CivilWar{Country: tag, People: most(citizens), Slaves: most(bySlaves), Seat: cc.Capital, Capital: capital}
		why = fmt.Sprintf("%s (%s) takes the part of the United States: %.1fM people, %.2fM of them slaves, %d slave states and %d free states", cc.Name, tag, float64(people[tag])/1e6, float64(slaves)/1e6, slave, free)
	}
	if best == nil {
		return nil, "no independent country in the Americas with both slave states and free states"
	}
	return best, why
}

// legacySlavery gives the country of the civil war the slavery law the United
// States have in 1836. Only under Legacy Slavery the game keeps slave states
// and free states apart. Under Slave Trade every state is a slave state, and the
// debate has no other side that could leave.
func (c *converter) legacySlavery(cc *Country) {
	i := slices.Index(cc.Laws, "law_slave_trade")
	if i < 0 {
		return
	}
	cc.Laws = slices.Clone(cc.Laws)
	cc.Laws[i] = "law_legacy_slavery"
	c.report("country %s (%s) starts with Legacy Slavery instead of Slave Trade, so that it has slave states and free states for the American Civil War", cc.Tag, cc.Name)
}

// biggest is the independent settled country with the most people for which
// suits holds.
func (c *converter) biggest(suits func(tag string, cc *Country) bool) string {
	over, people, best := c.overlords(), c.countryPeople(), ""
	for _, tag := range sortedKeys(c.w.Countries) {
		cc := c.w.Countries[tag]
		if people[tag] == 0 || cc.Type == "decentralized" || over[tag] != "" || best != "" && people[tag] <= people[best] {
			continue
		}
		if suits(tag, cc) {
			best = tag
		}
	}
	return best
}

// opiumWars finds the countries for the Opium Wars.
func (c *converter) opiumWars() (*OpiumWars, string) {
	tag := c.opiumBuyer()
	if tag == "" {
		return nil, "no big country whose people are obsessed with opium"
	}
	cc := c.w.Countries[tag]
	o, why := &OpiumWars{Country: tag, Recognized: cc.Type != "unrecognized"}, fmt.Sprintf("the people of %s (%s) are obsessed with opium; ", cc.Name, tag)
	if d := c.opium; d != nil && d.week > 0 {
		o.Seller = d.seller
		return o, why + fmt.Sprintf("it starts with buying %.0f%% of it from %s (%s)", 100*d.part, c.w.Countries[d.seller].Name, d.seller)
	}
	return o, why + "it takes China's part once it buys enough of it from another power"
}

// obsessed says whether a culture is obsessed with a good.
func (c *converter) obsessed(culture, good string) bool {
	for _, nc := range c.w.NewCultures {
		if nc.Key == culture {
			if len(nc.Obsessions) > 0 {
				return slices.Contains(nc.Obsessions, good)
			}
			culture = nc.Base
			break
		}
	}
	n := c.g.CultureNodes[culture]
	return n != nil && slices.Contains(n.ListOf("obsessions"), good)
}

// heavenlyKingdom finds the country for the Taiping rebellion.
func (c *converter) heavenlyKingdom(kin map[string][]string) (*HeavenlyKingdom, string) {
	const christian = "heritage_christian"
	han := slices.Concat([]string{"han", "hakka"}, kin["han"], kin["hakka"])
	tag := c.biggest(func(tag string, cc *Country) bool {
		if c.religionHeritage(cc.Religion) == christian || !slices.ContainsFunc(cc.Cultures, func(cu string) bool { return slices.Contains(han, cu) }) {
			return false
		}
		n := 0
		for st, regs := range c.w.Regions {
			if r := regs[tag]; r != nil && !r.Unincorporated && st != cc.Capital && slices.ContainsFunc(c.w.Homelands[st], func(cu string) bool { return cu == "han" || cu == "hakka" }) {
				n++
			}
		}
		return n > heavenStates
	})
	if tag == "" {
		return nil, "no country of the Chinese outside of Christianity"
	}
	over, people := c.overlords(), c.countryPeople()
	faiths := map[string]int{}
	for t, cc := range c.w.Countries {
		if people[t] > 0 && cc.Type == "recognized" && over[t] == "" && c.religionHeritage(cc.Religion) == christian {
			faiths[cc.Religion] += people[t]
		}
	}
	if len(faiths) == 0 {
		return nil, "no recognized Christian country to send missionaries"
	}
	cc, own := c.w.Countries[tag], map[string]int{}
	for _, regs := range c.w.Regions {
		if r := regs[tag]; r != nil {
			for _, p := range r.Pops {
				if c.religionHeritage(p.Religion) != christian {
					own[p.Religion] += p.Size
				}
			}
		}
	}
	h := &HeavenlyKingdom{Country: tag, Court: cc.Cultures[0], Faith: most(own), Mission: most(faiths)}
	return h, fmt.Sprintf("%s (%s) takes China's part, its people are mostly %s; the missionaries are %s", cc.Name, tag, h.Faith, h.Mission)
}

// nativeAmerican is the group of heritages of the peoples of the Americas before
// Europe came.
const nativeAmerican = "heritage_group_indigenous_american"

// nativeCulture: the culture is one of theirs.
func (c *converter) nativeCulture(cu string) bool {
	return c.g.HeritageGroup[c.g.CultureHeritage[cu]] == nativeAmerican
}

// nativeNations finds the countries that can unite into Turtle Island, and says
// whether there are any in North America. A country's main culture comes first.
func (c *converter) nativeNations() (n *NativeNations, why string, unite bool) {
	native := c.nativeCulture
	over, people := c.overlords(), c.countryPeople()
	n = &NativeNations{}
	var can, others []string
	for _, tag := range sortedKeys(c.w.Countries) {
		cc := c.w.Countries[tag]
		if people[tag] == 0 || !slices.ContainsFunc(cc.Cultures, native) {
			continue
		}
		main := native(cc.Cultures[0])
		if main && slices.ContainsFunc(cc.Cultures, func(cu string) bool { return !native(cu) }) {
			n.Mixed = append(n.Mixed, tag)
		}
		if cc.Type == "decentralized" || c.continentOf[cc.Capital] != "north_america" {
			continue
		}
		if !main {
			others = append(others, tag)
		} else if over[tag] == "" {
			can = append(can, tag)
		}
	}
	names := func(tags []string) string {
		sort.SliceStable(tags, func(i, j int) bool { return people[tags[i]] > people[tags[j]] })
		var l []string
		for i, t := range tags {
			if i == 5 {
				l = append(l, fmt.Sprintf("%d more", len(tags)-i))
				break
			}
			l = append(l, fmt.Sprintf("%s (%s)", c.w.Countries[t].Name, t))
		}
		return strings.Join(l, ", ")
	}
	why = "no independent Native nation in North America"
	if len(can) > 0 {
		why = "the Native nations can unite it: " + names(can)
	}
	if len(others) > 0 {
		why += "; not for countries with another main culture that accept a Native one: " + names(others)
	}
	return n, why, len(can) > 0
}

// religionHeritage is the group of religions a religion belongs to.
func (c *converter) religionHeritage(religion string) string {
	for _, r := range c.w.NewReligions {
		if r.Key == religion {
			return r.Heritage
		}
	}
	return c.tech.ReligionHeritage[religion]
}

// most is the key with the highest number, the first by name when equal.
func most(m map[string]int) string {
	best := ""
	for _, k := range sortedKeys(m) {
		if best == "" || m[k] > m[best] {
			best = k
		}
	}
	return best
}

// countryPeople is the number of people in each country.
func (c *converter) countryPeople() map[string]int {
	out := map[string]int{}
	for _, regs := range c.w.Regions {
		for tag, r := range regs {
			for _, p := range r.Pops {
				out[tag] += p.Size
			}
		}
	}
	return out
}
