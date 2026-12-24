package convert

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
)

// Relations between countries (Relations = eu5).
//
// EU5's opinions run from -200 to 200: a country calls another friendly from
// 75, and its computer countries work towards 100 with their neighbours.
// Victoria 3's relations run from -100 to 100, one number for two countries:
// cordial from 20, amicable, as an alliance needs, from 50, poor from -20.
// Three tenths of what the two think of each other makes friends cordial and
// rivals poor, and gives about as many of each as vanilla starts with.
//
// A save holds what countries remember of each other, not the whole opinion.
// The attitude it does hold fills that in: "friendly" means 75 or more. What
// the two have signed comes on top, by the points in
// data/official/diplomatic_map.txt.

const (
	opinionScale     = 0.3
	antagonismWeight = 4    // ANTAGONISM_IMPACT_ON_OPINION
	friendlyOpinion  = 75   // DISPOSITION_FRIENDLY_OPINION_THRESHOLD
	threatOpinion    = -30  // alarmed by the other, or after its land
	rivalOpinion     = -100 // opinion_rival
	warOpinion       = -200 // opinion_war
	bestRelations    = 80   // vanilla's highest at the start
)

// opinionOf is what is known of one country's opinion of another.
func opinionOf(v eu5.View, rival bool) float64 {
	if v.AtWar {
		return warOpinion
	}
	o := v.Opinion - antagonismWeight*math.Max(0, v.Antagonism)
	switch v.Attitude {
	case "friendly":
		o = math.Max(o, friendlyOpinion)
	case "alarmed", "covets":
		o += threatOpinion
	case "planning_war", "rivals":
		rival = true
	}
	if rival {
		o = math.Min(o, rivalOpinion)
	}
	return math.Max(-200, math.Min(200, o))
}

// loadBoosts reads the lines "25 = { royal_marriage guarantee }" of
// diplomatic_map.txt: the relations an EU5 agreement is worth.
func (c *converter) loadBoosts() map[string]float64 {
	out := map[string]float64{}
	b, err := os.ReadFile(filepath.Join(c.opt.DataDir, "official", "diplomatic_map.txt"))
	if err != nil {
		return out
	}
	for _, n := range pdx.Parse(b) {
		if v, err := strconv.ParseFloat(n.Key, 64); err == nil {
			for _, k := range n.Values() {
				out[k] += v
			}
		}
	}
	return out
}

func (c *converter) buildRelations() {
	if c.opt.Relations == "allies" {
		return
	}
	// the Victoria 3 country an EU5 country became, not one it was added to
	tagOf := func(id int64) string {
		tag := c.eu5ToTag[id]
		if cc := c.w.Countries[tag]; cc == nil || cc.EU5 == nil || cc.EU5.ID != id || cc.Type == "decentralized" {
			return ""
		}
		return tag
	}
	pair := func(a, b string) [2]string { return [2]string{min(a, b), max(a, b)} }
	rel := map[[2]string]float64{}

	rivals := map[[2]int64]bool{}
	for _, r := range c.s.Rivals {
		rivals[r] = true
	}
	views := map[[2]int64]eu5.View{}
	for _, v := range c.s.Views {
		views[[2]int64{v.From, v.To}] = v
	}
	for r := range rivals {
		if _, ok := views[r]; !ok {
			views[r] = eu5.View{From: r[0], To: r[1]}
		}
	}
	for k, v := range views {
		if a, b := tagOf(v.From), tagOf(v.To); a != "" && b != "" && a != b {
			rel[pair(a, b)] += opinionOf(v, rivals[k]) / 2 * opinionScale
		}
	}

	boosts, given := c.loadBoosts(), map[[3]string]bool{}
	boost := func(x, y int64, kind string) {
		a, b := tagOf(x), tagOf(y)
		p := pair(a, b)
		if k := [3]string{p[0], p[1], kind}; a != "" && b != "" && a != b && boosts[kind] != 0 && !given[k] {
			given[k] = true
			rel[p] += boosts[kind]
		}
	}
	for _, list := range [][]eu5.Relation{c.s.Subjects, c.s.Alliances, c.s.Marriages, c.s.OneWay} {
		for _, r := range list {
			boost(r.First, r.Second, r.Kind)
		}
	}
	for _, o := range c.s.Organizations {
		if boosts[o.Type] != 0 {
			for i, m := range o.Members {
				for _, n := range o.Members[i+1:] {
					boost(m, n, o.Type)
				}
			}
		}
	}

	// what Victoria 3 wants of countries with a pact, so that none ends on the first day
	least, most := map[[2]string]float64{}, map[[2]string]float64{}
	for _, p := range c.w.Pacts {
		k := pair(p.First, p.Second)
		switch p.Type {
		case "alliance":
			least[k] = 50
		case "defensive_pact", "personal_union":
			least[k] = 20
		case "guarantee_independence", "military_access":
			least[k] = 0
		case "rivalry", "embargo":
			most[k] = -20
		}
	}
	for k, v := range least {
		rel[k] = math.Max(rel[k], v)
	}
	for k, v := range most {
		rel[k] = math.Min(rel[k], v)
	}

	c.w.Relations = map[[2]string]int{}
	for k, v := range rel {
		if n := 5 * int(math.Round(math.Max(-bestRelations, math.Min(bestRelations, v))/5)); n != 0 {
			c.w.Relations[k] = n
		}
	}
	c.logRelations()
}

// Relation is what two countries think of each other at the start; 0 if
// nothing is known.
func (w *World) Relation(a, b string) int {
	return w.Relations[[2]string{min(a, b), max(a, b)}]
}

func (c *converter) logRelations() {
	good, bad, sum := 0, 0, 0
	of := map[string][]string{} // country -> the others, best first
	value := c.w.Relation
	for k, v := range c.w.Relations {
		sum += v
		if v >= 20 {
			good++
		} else if v <= -20 {
			bad++
		}
		of[k[0]], of[k[1]] = append(of[k[0]], k[1]), append(of[k[1]], k[0])
	}
	n := len(c.w.Relations)
	if n == 0 {
		c.logf("Relations: none, no country in EU5 has an opinion of another.")
		return
	}
	c.logf("Relations: %d pairs of countries like or dislike each other as in EU5: %d good (20 or more), %d bad (-20 or less), the rest in between; on average %+.0f.",
		n, good, bad, float64(sum)/float64(n))
	people := c.countryPeople()
	tags := sortedKeys(of)
	sort.SliceStable(tags, func(i, j int) bool { return people[tags[i]] > people[tags[j]] })
	for _, o := range tags {
		others := of[o]
		sort.Slice(others, func(i, j int) bool {
			if x, y := value(o, others[i]), value(o, others[j]); x != y {
				return x > y
			}
			return others[i] < others[j]
		})
		var best, worst []string
		for i, x := range others {
			if v := value(o, x); v > 0 && len(best) < 8 {
				best = append(best, fmt.Sprintf("%s %+d", x, v))
			}
			if x := others[len(others)-1-i]; value(o, x) < 0 && len(worst) < 8 {
				worst = append(worst, fmt.Sprintf("%s %+d", x, value(o, x)))
			}
		}
		c.report("relations %-4s with %d countries; best: %s; worst: %s", o, len(others), strings.Join(best, ", "), strings.Join(worst, ", "))
	}
}
