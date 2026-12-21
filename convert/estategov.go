package convert

// Government from EU5's estate power (estatepower.go): the ruling interest
// groups (RulingGroups = estates) and the strong crown modifier
// (StrongCrown = on).

import (
	"fmt"
	"sort"
	"strings"
)

// estateIG is the Victoria 3 interest group an EU5 estate becomes when it
// rules. The crown and the dhimmi have none.
var estateIG = map[string]string{
	"nobles_estate":   "ig_landowners",
	"tribes_estate":   "ig_landowners",
	"clergy_estate":   "ig_devout",
	"burghers_estate": "ig_petty_bourgeoisie",
	"peasants_estate": "ig_rural_folk",
	"cossacks_estate": "ig_armed_forces",
}

const (
	// rulingSecond: a second estate rules too when it holds this much of the
	// first's power (vanilla: 125 countries with one ruling group, 28 with two)
	rulingSecond = 0.9
	// strongCrownShare: countries whose crown holds this much of the power
	// (or with EU5's absolute rule) get the strong crown modifier; not
	// republics, where EU5's crown is the elected government.
	strongCrownShare = 0.65
)

// estateGovernment sets the ruling interest groups and the strong crown of
// the converted countries.
func (c *converter) estateGovernment() {
	if c.opt.RulingGroups != "estates" && c.opt.StrongCrown != "on" {
		return
	}
	groups, strong, n := map[string]int{}, 0, 0
	for _, tag := range sortedKeys(c.w.Countries) {
		cc := c.w.Countries[tag]
		if cc == nil || cc.Kind != "converted" || cc.EU5 == nil {
			continue
		}
		p := c.estatePowers(cc.EU5)
		if p == nil {
			continue
		}
		n++
		if c.opt.RulingGroups == "estates" {
			cc.RulingGroups = rulingGroups(p)
			for _, g := range cc.RulingGroups {
				groups[g]++
			}
		}
		if c.opt.StrongCrown == "on" && cc.EU5.Government != "republic" && (cc.EU5.Laws["crown_rights_laws"] == "absolute_rule_policy" || p["crown_estate"] >= strongCrownShare) {
			cc.StrongCrown = true
			strong++
		}
	}
	if c.opt.RulingGroups == "estates" {
		var parts []string
		for _, g := range sortedKeys(groups) {
			parts = append(parts, fmt.Sprintf("%s %d", strings.TrimPrefix(g, "ig_"), groups[g]))
		}
		c.logf("RulingGroups = estates: the strongest EU5 estates rule in %d countries: %s.", n, strings.Join(parts, ", "))
	}
	if c.opt.StrongCrown == "on" {
		c.logf("StrongCrown = on: %d countries (not republics; EU5 absolute rule or %.0f%%+ crown power) start with a strong crown: armed forces weaker, reforms easier, fading over %d years.", strong, 100*strongCrownShare, LegacyMonths/12)
	}
}

// rulingGroups picks the interest groups of the strongest estate, and of the
// second strongest when it holds rulingSecond of the first's power.
func rulingGroups(p map[string]float64) []string {
	type es struct {
		ig string
		pw float64
	}
	by := map[string]float64{}
	for e, v := range p {
		if ig := estateIG[e]; ig != "" && v > 0 {
			by[ig] += v
		}
	}
	var l []es
	for ig, v := range by {
		l = append(l, es{ig, v})
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].pw != l[j].pw {
			return l[i].pw > l[j].pw
		}
		return l[i].ig < l[j].ig
	})
	var out []string
	for i, x := range l {
		if i == 0 || (i == 1 && x.pw >= rulingSecond*l[0].pw) {
			out = append(out, x.ig)
		}
	}
	return out
}
