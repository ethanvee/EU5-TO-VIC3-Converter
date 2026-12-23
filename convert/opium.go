package convert

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"eu5tovic3/pdx"
)

// The opium trade behind the Opium Wars (HistoricalEvents = adapted).
//
// The wars begin when more than a quarter of the opium on China's market comes
// from one major power. In vanilla 1836 that is Britain, with the opium of
// Bengal. A converted China bought none, because it grew too much itself: EU5
// has no opium, so medicaments, saffron, pepper, cloves and chili stand in for
// it, and those are all over China. In a test game it got 72 of the 186 opium
// fields of the world. Vanilla has 21 of 168 there, and 88 in Bengal, Bihar and
// Awadh.
//
// So the two countries of the Opium Wars get vanilla's part of the fields:
//
//   - the buyer, China, keeps no bigger part of the world's opium fields than
//     vanilla has in its states. On the others it grows silk, or else grain;
//   - the seller gets them, up to the part vanilla has in its states, and there.
//     It is the great power that then has the most opium fields and can sell
//     enough: with trade centers, and no friend of the buyer, because friends
//     don't go to war. The subjects of both count as their land, because they
//     share a market: Britain sold the opium of the East India Company;
//   - their trade centers start with the opium, in the room that the goods for
//     the industries leave (starttrade.go). As in vanilla it is a bit more than
//     half of the opium on China's market, and never less for its people than
//     there, if the seller has the trade centers for it. It is at most half of
//     what the seller makes.
//
// When no great power can sell enough, nothing changes, and it is up to the game
// whether the wars come. With Economy = vanilla the fields are vanilla's
// already, and only the trade is added.

const (
	opium      = "opium"
	opiumField = "building_opium_plantation"
	silkFarm   = "building_silk_plantation"
	// opiumBought is the part of the opium on China's market that it buys in
	// vanilla 1836: 500 a week, next to the 420 of its own fields.
	opiumBought = 500.0 / 920
	// opiumEach is how much that is for every one of its 366 million people.
	opiumEach = 500.0 / 366.4e6
	// opiumSold is the most a country sells of the opium it makes.
	opiumSold = 0.5
	// opiumEnough: with less than this the seller won't have the quarter that
	// the Opium Wars need once others sell opium too.
	opiumEnough = 1.0 / 3
)

// opiumDeal is who sells opium to the country of the Opium Wars at the start.
type opiumDeal struct {
	buyer, seller string
	week, part    float64 // how much a week, and which part of the opium on the buyer's market
}

// opiumBuyer is the country that takes China's part in the Opium Wars: the
// biggest one whose people are obsessed with opium.
func (c *converter) opiumBuyer() string {
	tag := c.biggest(func(_ string, cc *Country) bool {
		return slices.ContainsFunc(cc.Cultures, func(cu string) bool { return c.obsessed(cu, opium) })
	})
	if tag == "" || c.countryPeople()[tag] <= opiumPeople {
		return ""
	}
	return tag
}

// opiumUnits is how many units a buyer with this many people gets from a seller
// with room in its trade centers, by the opium both make each week, and which
// part of the opium on the buyer's market that is.
func opiumUnits(people int, buyerMakes, sellerMakes, unit float64, room int) (units int, part float64) {
	want := math.Max(float64(people)*opiumEach, buyerMakes*opiumBought/(1-opiumBought))
	units = min(room, int(math.Min(want, opiumSold*sellerMakes)/unit+0.5))
	if units <= 0 {
		return 0, 0
	}
	sold := float64(units) * unit
	return units, sold / (buyerMakes + sold)
}

// opiumFields chooses who sells the opium and, when the buildings come from EU5
// (move), gives both countries vanilla's part of the fields.
func (c *converter) opiumFields(move bool) {
	if !c.adaptEvents() {
		return
	}
	buyer := c.opiumBuyer()
	if buyer == "" {
		return
	}
	fields, vanilla := c.opiumLand()
	world, has := 0, int(fields.in(buyer))
	for _, n := range fields.levels {
		world += int(n)
	}
	spare := 0
	if move {
		spare = max(0, has-int(math.Round(vanilla.in(buyer))))
	}
	seller, more := c.opiumSeller(buyer, spare, fields, vanilla)
	if seller == "" {
		c.logf("Opium Wars: %s has %d of the %d opium fields of the world, and no great power that isn't its friend can sell it enough opium. It is up to the game whether the wars come.", buyer, has, world)
		return
	}
	c.opium = &opiumDeal{buyer: buyer, seller: seller}
	if spare == 0 {
		return
	}
	instead := c.lessOpium(buyer, has-spare, fields)
	got := c.moreOpium(seller, more, fields, vanilla)
	c.logf("Opium Wars: EU5 has no opium, only herbs and spices that stand in for it. %s keeps vanilla 1836's part of the opium fields, %d of its %d, and has more of other crops (%s). %s, which had %.0f, gets %s.",
		buyer, has-spare, has, counts(instead, "building_"), seller, fields.in(seller), counts(got, "STATE_"))
}

// opiumLand is how many opium fields every state part has.
type opiumLand struct {
	levels map[subKey]float64
	market func(string) string
}

// in adds up the fields in a country's market: its own and its subjects'.
func (l opiumLand) in(tag string) (n float64) {
	for _, k := range sortedSubKeys(l.levels) {
		if l.market(k.o) == tag {
			n += l.levels[k]
		}
	}
	return n
}

// opiumLand is the opium fields there are, and those there would be with every
// state's part of vanilla 1836's. They count for the main owner of the state.
func (c *converter) opiumLand() (fields, vanilla opiumLand) {
	fields = opiumLand{map[subKey]float64{}, c.markets()}
	vanilla = opiumLand{map[subKey]float64{}, fields.market}
	now, then := 0.0, 0.0
	for st, owners := range c.w.Buildings {
		for o := range owners {
			if n := c.levelsOf(subKey{st, o}, opiumField); n > 0 {
				fields.levels[subKey{st, o}] = float64(n)
				now += float64(n)
			}
		}
	}
	for _, vb := range c.g.Buildings {
		if t, lv := vanillaLevels(vb.Node); t == opiumField {
			vanilla.levels[subKey{vb.State, c.mainOwnerOf(vb.State)}] += float64(lv)
			then += float64(lv)
		}
	}
	for k := range vanilla.levels {
		vanilla.levels[k] *= now / then
	}
	return fields, vanilla
}

// opiumSeller is the great power that sells the buyer its opium, and how many
// of the fields the buyer has to spare it gets.
func (c *converter) opiumSeller(buyer string, spare int, fields, vanilla opiumLand) (seller string, more int) {
	unit := 0.0
	if g := c.g.LoadGoods()[opium]; g != nil {
		unit = g.Quantity
	}
	each, _ := c.perLevel(&pdx.Node{Children: []*pdx.Node{{Key: "building", Value: opiumField}}}, opium)
	if unit <= 0 || each <= 0 {
		return "", 0
	}
	friends := map[string]bool{buyer: true}
	for _, p := range c.w.Pacts {
		switch {
		case p.Type == "rivalry" || p.Type == "truce":
		case p.First == buyer:
			friends[p.Second] = true
		case p.Second == buyer:
			friends[p.First] = true
		}
	}
	room := map[string]int{} // market -> units its trade centers have at least left (starttrade.go)
	for st, owners := range c.w.Buildings {
		for o := range owners {
			if k := (subKey{st, o}); c.reachesWorld(k) {
				room[fields.market(o)] += int(float64(c.levelsOf(k, vicTradeCenter)*tradePerLevel) * (1 - tradeStart))
			}
		}
	}
	most, people := 0, c.countryPeople()[buyer]
	for _, tag := range sortedKeys(c.w.Countries) {
		cc := c.w.Countries[tag]
		if friends[tag] || fields.market(tag) != tag || cc.Type != "recognized" || cc.EU5 == nil || !cc.EU5.GreatPower {
			continue
		}
		n := int(fields.in(tag))
		gets := min(spare, max(0, int(math.Round(vanilla.in(tag)))-n))
		_, part := opiumUnits(people, (fields.in(buyer)-float64(spare))*each, float64(n+gets)*each, unit, min(room[tag], room[buyer]))
		if part >= opiumEnough && n+gets > most {
			seller, more, most = tag, gets, n+gets
		}
	}
	return seller, more
}

// lessOpium leaves a country and its subjects this many opium fields, in every
// state its part of them, and grows something else on the others. It returns
// what.
func (c *converter) lessOpium(tag string, keep int, fields opiumLand) map[string]int {
	now, left := map[string]float64{}, map[string]int{}
	for k, n := range fields.levels {
		if fields.market(k.o) == tag {
			now[k.st+" "+k.o] = n
		}
	}
	for _, p := range largestRemainder(keep, now) {
		left[p.key] = p.n
	}
	instead := map[string]int{}
	for _, k := range sortedSubKeys(fields.levels) {
		at := k.st + " " + k.o
		free := int(now[at]) - left[at]
		if free == 0 {
			continue
		}
		c.setLevels(k, opiumField, left[at])
		here := map[string]int{}
		for _, crop := range c.besideOpium(k) {
			if n := min(free, c.roomFor(k, crop)); n > 0 {
				c.setLevels(k, crop, c.levelsOf(k, crop)+n)
				here[crop], instead[crop] = n, instead[crop]+n
				free -= n
			}
		}
		c.report("opium    %-28s %-4s %d of its %.0f opium fields left, instead %s", k.st, k.o, left[at], now[at], counts(here, "building_"))
	}
	return instead
}

// moreOpium gives a country and its subjects more opium fields, in the states
// that have fewer than with vanilla's part of them. It returns where.
func (c *converter) moreOpium(tag string, n int, fields, vanilla opiumLand) map[string]int {
	lacks, got, in := map[string]float64{}, map[string]int{}, map[string]subKey{}
	for k, v := range vanilla.levels {
		if v -= fields.levels[k]; fields.market(k.o) == tag && v > 0 {
			lacks[k.st], in[k.st] = v, k // a state has one main owner
		}
	}
	fill(n, lacks, func(st string) int {
		return min(int(math.Ceil(lacks[st]))-got[st], c.roomFor(in[st], opiumField))
	}, func(st string, lv int) {
		c.setLevels(in[st], opiumField, c.levelsOf(in[st], opiumField)+lv)
		got[st] += lv
	})
	for _, st := range sortedKeys(got) {
		c.report("opium    %-28s %-4s %d opium fields, %d more", st, in[st].o, c.levelsOf(in[st], opiumField), got[st])
	}
	return got
}

// besideOpium lists what a state part can grow instead of opium: silk, then
// grain, the kind it has most of first.
func (c *converter) besideOpium(k subKey) []string {
	var out []string
	for t := range c.stateRes(k.st).arableOK {
		if t == silkFarm || c.tech.BuildingGroup[t] == "bg_staple_crops" {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a == silkFarm) != (b == silkFarm) {
			return a == silkFarm
		}
		if la, lb := c.levelsOf(k, a), c.levelsOf(k, b); la != lb {
			return la > lb
		}
		return a < b
	})
	return out
}

// roomFor is how many more levels of a building on farmland a state part has
// the land and the workers for, and its country the technology.
func (c *converter) roomFor(k subKey, t string) int {
	reg, req := c.w.Regions[k.st][k.o], c.tech.BuildingReq[t]
	if reg == nil || len(req) > 0 && !anyTech(c.techsOf(c.w.Countries[k.o]), req) {
		return 0
	}
	res := c.stateRes(k.st)
	land := res.arable
	if res.provinces > 0 {
		land = math.Floor(land * float64(len(reg.Provinces)) / float64(res.provinces))
	}
	jobs := float64(reg.Total) * workingAdultRatio * maxEmployment
	for _, b := range c.w.Buildings[k.st][k.o] {
		bt, lv := vanillaLevels(b.Node)
		if strings.HasPrefix(bt, "building_subsistence") {
			continue
		}
		if res.arableOK[bt] {
			land -= float64(lv)
		}
		if !militaryBuilding[bt] {
			jobs -= float64(lv) * c.tech.BuildingJobs[bt]
		}
	}
	return max(0, int(math.Min(land, jobs/c.jobsPerLevel(t))))
}

// levelsOf is how many levels of a building a state part has.
func (c *converter) levelsOf(k subKey, t string) (n int) {
	for _, b := range c.w.Buildings[k.st][k.o] {
		if bt, lv := vanillaLevels(b.Node); bt == t {
			n += lv
		}
	}
	return n
}

// setLevels gives a state part this many levels of a building of EU5's economy.
// Its production methods stay.
func (c *converter) setLevels(k subKey, t string, levels int) {
	n := c.econBuilding(t, k.st, k.o, levels)
	var bs []*buildingOut
	for _, b := range c.w.Buildings[k.st][k.o] {
		if bt, _ := vanillaLevels(b.Node); bt != t {
			bs = append(bs, b)
		} else if pm := b.Node.Get("activate_production_methods"); pm != nil {
			n.Children = append(n.Children, pm)
		}
	}
	if levels > 0 {
		bs = append(bs, &buildingOut{n})
	}
	if c.w.Buildings[k.st] == nil {
		c.w.Buildings[k.st] = map[string][]*buildingOut{}
	}
	c.w.Buildings[k.st][k.o] = bs
}

// opiumTrade starts the trade between the seller and the buyer, in the room
// their trade centers have left.
func (c *converter) opiumTrade() {
	d := c.opium
	if d == nil {
		return
	}
	market := c.markets()
	made, _ := c.goodsFlow(opium, market)
	taken := map[string]int{}
	for _, l := range c.w.Trade {
		taken[l.State+" "+l.Country] += max(l.Units, -l.Units)
	}
	room, sum := map[string]map[string]float64{d.buyer: {}, d.seller: {}}, map[string]int{}
	for st, owners := range c.w.Buildings {
		for o := range owners {
			at, k := room[market(o)], subKey{st, o}
			if at == nil || !c.reachesWorld(k) {
				continue
			}
			if n := c.levelsOf(k, vicTradeCenter)*tradePerLevel - taken[st+" "+o]; n > 0 {
				at[st+" "+o] = float64(n)
				sum[market(o)] += n
			}
		}
	}
	unit := c.g.LoadGoods()[opium].Quantity
	units, part := opiumUnits(c.countryPeople()[d.buyer], made[d.buyer], made[d.seller], unit, min(sum[d.buyer], sum[d.seller]))
	if part < opiumEnough {
		c.logf("Opium Wars: %s can sell %s only %.0f%% of the opium its market has. It is up to the game whether the wars come.", d.seller, d.buyer, 100*part)
		return
	}
	for tag, sign := range map[string]int{d.buyer: 1, d.seller: -1} {
		for _, p := range largestRemainder(units, room[tag]) {
			st, o, _ := strings.Cut(p.key, " ")
			c.addTrade(TradeLine{State: st, Country: o, Good: opium, Units: sign * p.n})
		}
	}
	sortTrade(c.w.Trade)
	d.week, d.part = float64(units)*unit, part
	c.logf("Opium Wars: %s starts with buying %.0f opium a week from %s, %.0f%% of what its market has (China in vanilla 1836: %.0f%%). The wars need more than 25%%.",
		d.buyer, d.week, d.seller, 100*part, 100*opiumBought)
}

// addTrade adds to what a trade center imports or exports of a good.
func (c *converter) addTrade(l TradeLine) {
	for i, x := range c.w.Trade {
		if x.State == l.State && x.Country == l.Country && x.Good == l.Good {
			c.w.Trade[i].Units += l.Units
			return
		}
	}
	c.w.Trade = append(c.w.Trade, l)
}

// counts writes how many of everything there are, without the prefix of the names.
func counts(n map[string]int, prefix string) string {
	var parts []string
	for _, k := range sortedKeys(n) {
		parts = append(parts, fmt.Sprintf("%s %d", strings.ReplaceAll(strings.TrimPrefix(k, prefix), "_", " "), n[k]))
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, ", ")
}
