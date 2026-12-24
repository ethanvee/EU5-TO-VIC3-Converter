package convert

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"eu5tovic3/pdx"
)

// Sailors. A warship needs a crew, the crews come from one pool of sailors for
// the whole country, and Naval Administrations fill that pool: 1,000 sailors a
// level in Victoria 3 1.15. The state pays them with or without ships, and a
// fleet whose ships have less than a tenth of their crew can't put to sea.
//
// Sailors = fleets (the default) counts the crews of the converted fleet and
// gives the country the levels for them and a quarter more, which is what the
// computer keeps (MONEY_SPENDING_NAVY_MIN_NEEDED_SAILORS_FACTOR) and what the
// navies of vanilla 1836 start with. They stand where the ships berth. A
// country with a fleet knows the admiralty technology.
//
// Sailors = vanilla leaves the Naval Administrations of 1836 with whoever owns
// their states now, as V1.24 did. In two test games most of China's and Japan's
// ships had no crew, because their land had 4 levels in 1836 and none, while
// England paid for Britain's 159 levels with a need of 21 and went bankrupt.

const (
	navalAdministration = "building_naval_administration"
	sailorMethod        = "pm_simple_sailor_recruitment"
	admiralty           = "admiralty"
	// spareSailors: levels for each level the crews need.
	spareSailors = 1.25
	// navalJobs: the share of a state's working adults its Naval
	// Administrations may employ. In vanilla the most is the Home Counties'
	// 85 levels, about a tenth.
	navalJobs = 0.1
	// tightNavalJobs is that share for countries with too few people for it.
	tightNavalJobs = 0.4
)

// fleetsBringSailors: the fleets decide the Naval Administrations. Without
// fleets from EU5 (an old save, or no EU5 game to read the ship types from)
// those of 1836 stay.
func (c *converter) fleetsBringSailors() bool {
	return c.opt.Sailors != "vanilla" && len(c.s.Subunits) > 0 && c.opt.Defs != nil &&
		c.tech.BuildingJobs[navalAdministration] > 0 && c.tech.PMSailors[sailorMethod] > 0
}

// sailorLevels is how many Naval Administrations a fleet with this crew needs.
func (c *converter) sailorLevels(crew float64) int {
	return int(math.Ceil(spareSailors*crew/c.tech.PMSailors[sailorMethod] - 1e-9))
}

// crewFleet gives a country the Naval Administrations for its fleet. crew is the
// crew of the ships at each state they berth in. It returns the levels it placed
// and those there are too few people for.
func (c *converter) crewFleet(tag string, crew map[string]float64) (placed map[string]int, short int) {
	sum, placed := 0.0, map[string]int{}
	for _, n := range crew {
		sum += n
	}
	cc := c.w.Countries[tag]
	levels := c.sailorLevels(sum)
	if cc == nil || levels <= 0 {
		return nil, 0
	}
	techs := map[string]bool{}
	for t := range c.techsOf(cc) {
		techs[t] = true
	}
	c.grantTech(cc, techs, admiralty)

	coast, land := map[string]float64{}, map[string]float64{}
	for st, owners := range c.w.Regions {
		if r := owners[tag]; r != nil {
			land[st] = float64(r.Total)
			if c.touchesSea(st, tag) {
				coast[st] = float64(r.Total)
			}
		}
	}
	// the states the ships berth in, then the other coasts, then inland
	for _, share := range []float64{navalJobs, tightNavalJobs} {
		room := func(st string) int {
			return int(land[st]*workingAdultRatio*share/c.tech.BuildingJobs[navalAdministration]) - placed[st]
		}
		for _, where := range []map[string]float64{crew, coast, land} {
			fill(levels, where, room, func(st string, n int) {
				placed[st] += n
				levels -= n
			})
		}
	}
	for _, st := range sortedKeys(placed) {
		n := c.econBuilding(navalAdministration, st, tag, placed[st])
		n.Children = append(n.Children, &pdx.Node{Key: "activate_production_methods", Op: "=", IsBlock: true, Children: []*pdx.Node{{Value: sailorMethod}}})
		if c.w.Buildings[st] == nil {
			c.w.Buildings[st] = map[string][]*buildingOut{}
		}
		c.w.Buildings[st][tag] = append(c.w.Buildings[st][tag], &buildingOut{n})
	}
	return placed, levels
}

// logSailors sums up the crews: levels per country, and what too few people
// left short.
func (c *converter) logSailors(sailors float64, levels, short map[string]int) {
	vanilla, total := 0, 0
	for _, vb := range c.g.Buildings {
		if t, lv := vanillaLevels(vb.Node); t == navalAdministration {
			vanilla += lv
		}
	}
	tags := sortedKeys(levels)
	sort.SliceStable(tags, func(i, j int) bool { return levels[tags[i]] > levels[tags[j]] })
	var most, lack []string
	for _, t := range tags {
		total += levels[t]
		if len(most) < 6 && levels[t] > 0 {
			most = append(most, fmt.Sprintf("%s %d", c.w.Countries[t].Name, levels[t]))
		}
		if short[t] > 0 {
			lack = append(lack, fmt.Sprintf("%s %d", c.w.Countries[t].Name, short[t]))
		}
		c.report("sailors  %-4s %d naval administrations for its fleet%s", t, levels[t], map[bool]string{true: fmt.Sprintf(" (too few people for %d more)", short[t])}[short[t] > 0])
	}
	c.logf("Sailors: the crews of all ships are %.0f sailors; %d naval administrations in %d countries bring them and a quarter more (vanilla 1836 has %d): %s, ...", sailors, total, len(tags), vanilla, strings.Join(most, ", "))
	if len(lack) > 0 {
		c.logf("Sailors: %d countries have too few people for the crews of their ships (levels short): %s.", len(lack), strings.Join(lack, ", "))
	}
}

func sumOf(m map[string]int) int {
	t := 0
	for _, v := range m {
		t += v
	}
	return t
}
