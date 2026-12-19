package convert

import (
	"fmt"
	"strings"

	"eu5tovic3/eu5"
)

// ColonyConversion = fading (off by default): recent colonies take on their
// owner's culture and religion faster for a while.
//
// EU5 keeps every owner a location has had (ownership_history). A location
// whose first owner came after the game start was colonised then. A state
// whose people live mostly (colonyShare) in locations colonised less than
// colonyYears before the save is a recent colony: at the start of the game
// its owner gets the decaying modifier eu5tovic3_recent_colony there (see
// output), +100% assimilation and conversion that fades to nothing over 20
// years.
//
// Victoria 3 never assimilates pops in their own homeland
// (ALLOW_ASSIMILATION_IN_HOMELANDS = no), so the culture part only moves people
// who live outside theirs. Conversion to the state religion works on everyone
// the religion laws allow (most allow all), at a tenth of the speed in
// unincorporated states (CONVERSION_UNINCORPORATED_MULT).

const (
	colonyYears = 100.0 // colonised less than this many years before the save
	colonyShare = 0.5   // part of a state's people in such locations
)

// dateYears turns an EU5 date into years.
func dateYears(d string) float64 {
	y, m, day := eu5.ParseDate(d)
	return float64(y) + float64(m-1)/12 + float64(day-1)/365
}

// markRecentColonies sets RecentColony on the region states that are recent
// colonies.
func (c *converter) markRecentColonies() {
	if c.opt.ColonyConversion != "fading" || c.s.Date == "" {
		return
	}
	start := 0.0
	for _, l := range c.s.Locations {
		if l.FirstOwned != "" {
			if y := dateYears(l.FirstOwned); start == 0 || y < start {
				start = y
			}
		}
	}
	now := dateYears(c.s.Date)
	var colonised int
	var ago [4]int // colonised < 25, 25-50, 50-100, 100+ years before the save
	tot := map[string]map[string]float64{}
	col := map[string]map[string]float64{}
	for _, l := range c.s.Locations {
		if l.FirstOwned == "" {
			continue
		}
		recent := false
		if y := dateYears(l.FirstOwned); y > start+0.01 {
			colonised++
			switch a := now - y; {
			case a < 25:
				ago[0]++
			case a < 50:
				ago[1]++
			case a < 100:
				ago[2]++
			default:
				ago[3]++
			}
			recent = now-y < colonyYears
		}
		people := 0.0
		for _, pid := range l.PopIDs {
			if p := c.s.Pops[pid]; p != nil {
				people += p.Size
			}
		}
		if people <= 0 {
			continue
		}
		for _, pw := range c.locW[l.Name] {
			st := c.g.ProvinceState[pw.Prov]
			o := c.w.ProvOwner[pw.Prov]
			if st == "" || o == "" {
				continue
			}
			if tot[st] == nil {
				tot[st], col[st] = map[string]float64{}, map[string]float64{}
			}
			tot[st][o] += people * pw.W
			if recent {
				col[st][o] += people * pw.W
			}
		}
	}
	n, owners, people := 0, map[string]bool{}, 0.0
	for _, st := range sortedKeys(tot) {
		for _, o := range sortedKeys(tot[st]) {
			r := c.w.Regions[st][o]
			if r == nil || tot[st][o] <= 0 || col[st][o]/tot[st][o] < colonyShare {
				continue
			}
			r.RecentColony = true
			n++
			owners[o] = true
			people += r.EU5Size
			c.report("recent colony %-28s %s: %.0f%% of its people in places colonised in the last %.0f years", st, o, 100*col[st][o]/tot[st][o], colonyYears)
		}
	}
	var by []string
	for i, s := range []string{"<25", "25-50", "50-100", "100+"} {
		by = append(by, fmt.Sprintf("%s %d", s, ago[i]))
	}
	c.logf("Recent colonies (ColonyConversion = fading): %d of %d locations were colonised after the start (years before the save: %s); %d states of %d owners (%.1fM people) assimilate and convert faster for 20 years.",
		colonised, len(c.s.Locations), strings.Join(by, ", "), n, len(owners), people/1e6)
}
