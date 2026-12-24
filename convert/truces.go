package convert

import (
	"fmt"
	"sort"
	"strings"

	"eu5tovic3/eu5"
)

// Truces: two countries that made peace in EU5 not long ago can't go to war
// again at once in Victoria 3 either (Truces = eu5).
//
// EU5's truces run for five years after the peace and up to ten more after a
// clear victory (eu5/forces.go). Victoria 3's own end after five, so what is
// left of a longer one is cut to that. Its natives take no part: a truce with
// them stops all colonisation of their land.

// longestTruce is Victoria 3's DEFAULT_TRUCE_MONTHS.
const longestTruce = 60

func (c *converter) buildTruces() {
	if c.opt.Truces == "off" {
		return
	}
	left := map[[2]string]int{}
	for _, t := range c.s.Truces {
		a, b := c.eu5ToTag[t.A], c.eu5ToTag[t.B]
		if ca, cb := c.w.Countries[a], c.w.Countries[b]; a == b || ca == nil || cb == nil || ca.Type == "decentralized" || cb.Type == "decentralized" {
			continue
		}
		// both countries keep the war, and the later end counts
		p := [2]string{min(a, b), max(a, b)}
		if m := min(eu5.MonthsBetween(c.s.Date, t.End), longestTruce); m > left[p] {
			left[p] = m
		}
	}
	pairs := make([][2]string, 0, len(left))
	for p := range left {
		pairs = append(pairs, p)
	}
	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i][0] < pairs[j][0] || pairs[i][0] == pairs[j][0] && pairs[i][1] < pairs[j][1]
	})
	full, with := 0, map[string]int{}
	for _, p := range pairs {
		c.w.Pacts = append(c.w.Pacts, Pact{First: p[0], Second: p[1], Type: "truce", Months: left[p]})
		if left[p] == longestTruce {
			full++
		}
		with[p[0]]++
		with[p[1]]++
	}
	if len(pairs) == 0 {
		c.logf("Truces: no two countries made peace recently in EU5.")
		return
	}
	tags := sortedKeys(with)
	sort.SliceStable(tags, func(i, j int) bool { return with[tags[i]] > with[tags[j]] })
	var most []string
	for _, o := range tags[:min(len(tags), 5)] {
		most = append(most, fmt.Sprintf("%s %d", o, with[o]))
	}
	c.logf("Truces: %d pairs of countries still have one from EU5, %d of them for the %d months Victoria 3's own last (most: %s).", len(pairs), full, longestTruce, strings.Join(most, ", "))
}
