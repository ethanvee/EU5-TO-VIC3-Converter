package convert

import (
	"fmt"
	"sort"
	"strings"

	"eu5tovic3/eu5"
)

// TechRanking = size (the default): big countries are compared with big ones
// and small ones with small ones, and each group gets the spread of technology
// it has in vanilla 1836.
//
// EU5 countries lie close together (half of them within 7% of the typical
// number of advances) and hundreds of small states do a little better than the
// large ones. Ranked all together, that left the largest countries at the
// bottom of Victoria 3's table: England 24th from below in every hundred in
// society, the Ottomans with 9 technologies. In vanilla no settled country of
// 2 million people or more starts that low (43 of 44 are on tier 1-4) and all
// tier 1 countries are large.
//
// Within its group a country's place in each technology tree is half its
// overall level (all advances), half its advances in that tree, so that the
// focus EU5 lets a country pick in every age only shifts it. Production counts
// the advances that make goods (production buildings and methods, output, raw
// materials, roads), military those of war, society the others (government,
// trade, finance, diplomacy, culture). An advance counts by its age squared:
// medieval ones say little about 1836.
//
// TechRanking = world is the way of the ParadoxGameConverters EU5ToVic3
// converter: every country against all others, per tree, by age.

// bigCountryShare: countries with at least this share of the world's people
// are big: 2 million of vanilla 1836's 1,022 million.
const bigCountryShare = 2.0 / 1022

var (
	// tierStart is the score at which each technology tier (1-6) starts in
	// data/official/tech_setup.txt.
	tierStart = [6]float64{98, 79, 63, 30, 19, 0}
	// bigTiers and smallTiers are the vanilla 1836 countries (1.15.3, without
	// the decentralized) of 2 million people and more, and of fewer, that start
	// at each tier.
	bigTiers   = [6]float64{5, 10, 11, 17, 1, 0}
	smallTiers = [6]float64{0, 45, 36, 117, 38, 100}
)

// techScore is how far a country is in Victoria 3's technology trees, 0 to 100
// as data/official/tech_setup.txt counts it.
type techScore struct {
	prod, mil, soc float64
	big            bool // TechRanking = size: compared with the big countries
}

// sizeScore turns a country's place among those of its size (0 = last, 1 =
// first) into a score that gives the group the spread of tiers it has in vanilla.
func sizeScore(place float64, tiers [6]float64) float64 {
	total := 0.0
	for _, n := range tiers {
		total += n
	}
	at := place * total
	for t := len(tiers) - 1; t >= 0; t-- {
		if tiers[t] <= 0 {
			continue
		}
		if at > tiers[t] {
			at -= tiers[t]
			continue
		}
		end := 100.0
		if t > 0 {
			end = tierStart[t-1]
		}
		return tierStart[t] + at/tiers[t]*(end-tierStart[t])
	}
	return 100
}

// advanceTree is the Victoria 3 technology tree an EU5 advance stands for:
// "production", "military" or "society".
func advanceTree(a *eu5.AdvanceDef, buildings map[string]*eu5.BuildingDef) string {
	if a.Category == "mil" {
		return "military"
	}
	if a.Goods {
		return "production"
	}
	for _, t := range a.Buildings {
		d := buildings[t]
		if d == nil {
			continue
		}
		switch d.Category {
		case "consumer_goods_category", "basic_industry_category", "weapons_industry_category", "rgo_building_category", "rgo_enhancement_category":
			return "production"
		case "military_category", "defense_category", "naval_category":
			return "military"
		}
	}
	return "society"
}

// places gives every id its place by v: 0 for the lowest, 1 for the highest;
// equal values share a place.
func places(ids []int64, v map[int64]float64) map[int64]float64 {
	s := append([]int64(nil), ids...)
	sort.SliceStable(s, func(i, j int) bool { return v[s[i]] < v[s[j]] })
	out := map[int64]float64{}
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && v[s[j]] == v[s[i]] {
			j++
		}
		for k := i; k < j; k++ {
			out[s[k]] = (float64(i) + float64(j)) / 2 / float64(len(s))
		}
		i = j
	}
	return out
}

// scoresBySize are the scores for TechRanking = size.
func (c *converter) scoresBySize(conv []int64) map[int64]techScore {
	people := 0.0
	for _, id := range conv {
		people += c.s.Countries[id].Population
	}
	trees := map[string]map[int64]float64{"production": {}, "military": {}, "society": {}, "all": {}}
	var big, small []int64
	for _, id := range conv {
		ec := c.s.Countries[id]
		for _, a := range ec.AdvanceList {
			if d := c.opt.Defs.Advances[a]; d != nil {
				w := float64(d.Age * d.Age)
				trees[advanceTree(d, c.opt.Defs.Buildings)][id] += w
				trees["all"][id] += w
			}
		}
		if ec.ScorePlace > 0 { // EU5 score place breaks ties
			for _, t := range trees {
				t[id] += 1 / float64(ec.ScorePlace)
			}
		}
		if people > 0 && ec.Population >= people*bigCountryShare {
			big = append(big, id)
		} else {
			small = append(small, id)
		}
	}
	out := map[int64]techScore{}
	for _, g := range []struct {
		ids   []int64
		tiers [6]float64
		big   bool
	}{{big, bigTiers, true}, {small, smallTiers, false}} {
		level := places(g.ids, trees["all"])
		score := func(tree string) map[int64]float64 {
			own, both := places(g.ids, trees[tree]), map[int64]float64{}
			for _, id := range g.ids {
				both[id] = level[id] + own[id]
			}
			p := places(g.ids, both)
			for id, v := range p {
				p[id] = sizeScore(v, g.tiers)
			}
			return p
		}
		prod, mil, soc := score("production"), score("military"), score("society")
		for _, id := range g.ids {
			out[id] = techScore{prod[id], mil[id], soc[id], g.big}
		}
	}
	return out
}

// scoresByWorld are the scores for TechRanking = world.
func (c *converter) scoresByWorld(conv []int64) map[int64]techScore {
	sums := map[int64]techScore{}
	for _, id := range conv {
		ec := c.s.Countries[id]
		var s techScore
		for _, a := range ec.AdvanceList {
			d := c.opt.Defs.Advances[a]
			if d == nil {
				continue
			}
			switch d.Category {
			case "mil":
				s.mil += float64(d.Age)
			case "dip":
				s.prod += float64(d.Age)
			default:
				s.soc += float64(d.Age)
			}
		}
		if ec.ScorePlace > 0 { // EU5 score place breaks ties
			bonus := 1.0 / float64(ec.ScorePlace)
			s.prod += bonus
			s.mil += bonus
			s.soc += bonus
		}
		sums[id] = s
	}
	percentile := func(get func(techScore) float64) map[int64]float64 {
		ids := append([]int64(nil), conv...)
		sort.SliceStable(ids, func(i, j int) bool { return get(sums[ids[i]]) < get(sums[ids[j]]) })
		out := map[int64]float64{}
		for i, id := range ids {
			out[id] = float64(i+1) / float64(len(ids)) * 100
		}
		return out
	}
	prod := percentile(func(s techScore) float64 { return s.prod })
	mil := percentile(func(s techScore) float64 { return s.mil })
	soc := percentile(func(s techScore) float64 { return s.soc })
	out := map[int64]techScore{}
	for _, id := range conv {
		out[id] = techScore{prod: prod[id], mil: mil[id], soc: soc[id]}
	}
	return out
}

// logTechRanking logs the technology scores of the most populous countries.
func (c *converter) logTechRanking(conv []int64, scores map[int64]techScore) {
	ids := append([]int64(nil), conv...)
	sort.SliceStable(ids, func(i, j int) bool { return c.s.Countries[ids[i]].Population > c.s.Countries[ids[j]].Population })
	big := 0
	var s []string
	for i, id := range ids {
		x := scores[id]
		if x.big {
			big++
		}
		tag := c.eu5ToTag[id]
		if cc := c.w.Countries[tag]; cc != nil {
			c.report("tech     %-4s %-28s production %.0f, military %.0f, society %.0f: %d technologies", tag, cc.Name, x.prod, x.mil, x.soc, len(cc.Techs))
			if i < 12 {
				s = append(s, fmt.Sprintf("%s (%s) %.0f/%.0f/%.0f", tag, cc.EU5.Tag, x.prod, x.mil, x.soc))
			}
		}
	}
	how := "every country against all others (TechRanking = world)"
	if c.opt.TechRanking != "world" {
		how = fmt.Sprintf("%d big countries (%.1fM+ people here, as 2M of vanilla 1836) against each other, the %d others against each other", big, bigCountryShare*c.people(conv)/1000, len(ids)-big)
	}
	c.logf("Technology: from EU5 advances (tech_setup.txt), %s. Production/military/society scores (0-100) of the largest: %s.", how, strings.Join(s, ", "))
}

func (c *converter) people(ids []int64) float64 {
	n := 0.0
	for _, id := range ids {
		n += c.s.Countries[id].Population
	}
	return n
}
