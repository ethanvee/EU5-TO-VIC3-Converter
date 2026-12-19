package convert

// Great powers (RankThresholds, GreatPowerLegacy). Ported from Damiaan's
// EU5toVic3 converter (version 15).

import (
	"fmt"
	"sort"
	"strings"
)

// LegacyMonths is how long the great power legacy prestige lasts.
const LegacyMonths = 240

// rankScale keeps the prestige a country needs for a rank at about the vanilla
// level (RankThresholds = scaled). Victoria 3 compares prestige with the
// average of all countries that use prestige; a converted world has many more
// small countries than 1836, which pulls the average down and makes far too
// many great powers.
func (c *converter) rankScale() {
	c.w.RankScale = 1
	if c.opt.RankMode != "scaled" {
		return
	}
	vanilla := map[string]bool{}
	for _, tag := range c.g.VanillaOwner {
		if d := c.g.Countries[tag]; d != nil && d.Type != "decentralized" {
			vanilla[tag] = true
		}
	}
	converted := 0
	for _, tag := range c.w.Order {
		if cc := c.w.Countries[tag]; cc != nil && cc.Type != "decentralized" {
			converted++
		}
	}
	if len(vanilla) == 0 || converted <= len(vanilla) {
		return
	}
	c.w.RankScale = float64(converted) / float64(len(vanilla))
	c.logf("Ranks: %d countries use prestige (1836 has %d), so the prestige needed for each rank is multiplied by %.2f to keep the bar at the 1836 level.",
		converted, len(vanilla), c.w.RankScale)
}

// greatPowerLegacy gives the strongest EU5 great powers extra starting
// prestige (GreatPowerLegacy = N), so that the first Victoria 3 great powers
// are the EU5 ones and not small countries that happen to lead a goods
// leaderboard. The bonus is proportional to the EU5 great power score and
// fades over 20 years; then Victoria 3's own rules decide.
func (c *converter) greatPowerLegacy() {
	n := c.opt.GreatPowerLegacy
	if n <= 0 {
		return
	}
	subject := map[string]bool{}
	for _, p := range c.w.Pacts {
		switch p.Type {
		case "alliance", "friendship", "rivalry", "defensive_pact":
		default:
			subject[p.Second] = true
		}
	}
	type cand struct {
		tag   string
		score float64
	}
	var cs []cand
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		if cc == nil || cc.Kind != "converted" || cc.EU5 == nil || cc.Type != "recognized" || subject[tag] || !cc.EU5.GreatPower || cc.EU5.GreatPowerScore <= 0 {
			continue
		}
		cs = append(cs, cand{tag, cc.EU5.GreatPowerScore})
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].score > cs[j].score })
	if len(cs) > n {
		cs = cs[:n]
	}
	if len(cs) == 0 {
		c.logf("Great power legacy: no recognized, independent EU5 great power was converted.")
		return
	}
	// 60 to 120 prestige: enough to clear the (scaled) great power bar of a
	// converted world, while the leader keeps its lead
	top := cs[0].score
	var parts []string
	for _, x := range cs {
		cc := c.w.Countries[x.tag]
		cc.PrestigeLegacy = int(60 + 60*x.score/top + 0.5)
		parts = append(parts, fmt.Sprintf("%s +%d", x.tag, cc.PrestigeLegacy))
	}
	c.logf("Great power legacy: the %d strongest EU5 great powers start with extra prestige that fades over %d years: %s.",
		len(cs), LegacyMonths/12, strings.Join(parts, ", "))
}
