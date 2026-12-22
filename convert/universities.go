package convert

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"eu5tovic3/eu5"
)

// Universities = countries (the default). Three things kept EU5's universities
// out of Victoria 3:
//   - Victoria 3 needs Academia for them, which a country can lack however many
//     universities it built in EU5 (Africa's 57);
//   - the world has about 80 levels for over a thousand state parts. Shared out
//     between states, a country with one university in every state got none,
//     and France's 32 and Novgorod's 46 were lost as well;
//   - EU5's schools counted as much as its universities, so that a Chinese city
//     with a university, a Confucian school, a madrasa and a medical school
//     counted four times.
//
// Now countries with several EU5 universities know Academia, the levels are
// shared between the countries first and then between a country's states, and a
// school counts where there is no university, for less.
//
// Universities = states is the way it was.

const (
	eu5University = "university"
	vicUniversity = "building_university"
	// academiaFrom: a country whose EU5 land had at least this many
	// universities gets Victoria 3's Academia technology.
	academiaFrom = 5.0
	// schoolShare is what a school counts in a place without a university.
	schoolShare = 0.25
)

// grantAcademia gives the country Academia, and what it needs, when its land
// had enough universities in EU5. It runs before the laws are chosen: private
// schools need the technology.
func (c *converter) grantAcademia(cc *Country) {
	if c.opt.Universities == "states" || strings.EqualFold(c.opt.Economy, "vanilla") || cc.EU5 == nil {
		return
	}
	if c.eu5Unis == nil {
		c.eu5Unis = map[string]float64{}
		for _, b := range c.s.Buildings {
			l := c.s.Locations[b.Location]
			if b.Type != eu5University || b.Level <= 0 || l == nil {
				continue
			}
			for _, pw := range c.locW[l.Name] {
				if o := c.w.ProvOwner[pw.Prov]; o != "" {
					c.eu5Unis[o] += float64(b.Level) * pw.W
				}
			}
		}
	}
	// a location on the edge of a province counts for a part, so round
	if math.Round(c.eu5Unis[cc.Tag]) < academiaFrom || c.techsOf(cc)["academia"] {
		return
	}
	techs := map[string]bool{}
	for t := range c.techsOf(cc) {
		techs[t] = true
	}
	c.grantTech(cc, techs, "academia")
	if techs["academia"] {
		c.academia = append(c.academia, cc.Tag)
		c.report("university %-4s gets the academia technology: %.0f EU5 universities", cc.Tag, c.eu5Unis[cc.Tag])
	}
}

// learningPlaces is how much each location counts for universities: the levels
// of its university, or a part of one for a school without a university. schools
// are the EU5 buildings that stand for a Victoria 3 university.
func learningPlaces(buildings []eu5.Building, schools map[string]bool) map[int]float64 {
	out := map[int]float64{}
	for _, b := range buildings {
		if b.Type == eu5University && b.Level > 0 {
			out[b.Location] += float64(b.Level)
		}
	}
	for _, b := range buildings {
		if schools[b.Type] && b.Level > 0 && out[b.Location] == 0 {
			out[b.Location] = schoolShare
		}
	}
	return out
}

// byCountry shares n levels between the countries by the sum of their state
// parts' shares, and each country's levels between its state parts: those with
// the building in EU5 (score) if it had any. What does not fit goes to the
// others in the next round.
func byCountry(n int, share, score map[subKey]float64, fits func(subKey) bool, take func(subKey)) map[subKey]int {
	placed := map[subKey]int{}
	for round := 0; round < 6 && n > 0; round++ {
		states := map[string][]subKey{}
		had := map[string]bool{}
		for _, k := range sortedSubKeys(share) {
			if share[k] <= 0 || !fits(k) {
				continue
			}
			if score[k] > 0 && !had[k.o] {
				had[k.o], states[k.o] = true, nil
			}
			if score[k] > 0 || !had[k.o] {
				states[k.o] = append(states[k.o], k)
			}
		}
		// the whole country's share counts, also of the states left out above
		total := map[string]float64{}
		for _, k := range sortedSubKeys(share) {
			if len(states[k.o]) > 0 && share[k] > 0 {
				total[k.o] += share[k]
			}
		}
		before := n
		for _, o := range largestRemainder(n, total) {
			part := map[string]float64{}
			at := map[string]subKey{}
			for _, k := range states[o.key] {
				part[k.st], at[k.st] = share[k], k
			}
			for _, s := range largestRemainder(o.n, part) {
				for i := 0; i < s.n && fits(at[s.key]); i++ {
					take(at[s.key])
					placed[at[s.key]]++
					n--
				}
			}
		}
		if n == before {
			break
		}
	}
	return placed
}

// logUniversities says who got the n university levels.
func (c *converter) logUniversities(n int, placed map[subKey]int) {
	by := map[string]int{}
	total := 0
	for k, lv := range placed {
		by[k.o] += lv
		total += lv
	}
	tags := sortedKeys(by)
	sort.SliceStable(tags, func(i, j int) bool { return by[tags[i]] > by[tags[j]] })
	var parts []string
	for _, o := range tags {
		c.report("university %-4s %d levels in Victoria 3, %.0f EU5 universities", o, by[o], c.eu5Unis[o])
		if len(parts) < 12 {
			parts = append(parts, fmt.Sprintf("%s %d", o, by[o]))
		}
	}
	c.logf("Universities: %d of %d levels shared between %d countries first, then between each country's states (%s%s); %d countries with %.0f or more EU5 universities got the academia technology.",
		total, n, len(by), strings.Join(parts, ", "), map[bool]string{true: ", ..."}[len(by) > len(parts)], len(c.academia), academiaFrom)
}

type portion struct {
	key string
	n   int
}

// largestRemainder divides n whole things by weight: everyone gets the whole
// part of its share, the largest remainders get the rest.
func largestRemainder(n int, weight map[string]float64) []portion {
	keys := sortedKeys(weight)
	total := 0.0
	for _, k := range keys {
		total += weight[k]
	}
	if n <= 0 || total <= 0 {
		return nil
	}
	var out []portion
	rest := map[string]float64{}
	left := n
	for _, k := range keys {
		ideal := float64(n) * weight[k] / total
		whole := int(ideal + 1e-9)
		rest[k] = ideal - float64(whole)
		left -= whole
		out = append(out, portion{k, whole})
	}
	sort.SliceStable(out, func(i, j int) bool { return rest[out[i].key] > rest[out[j].key]+1e-12 })
	for i := 0; i < left && i < len(out); i++ {
		out[i].n++
	}
	kept := out[:0]
	for _, p := range out {
		if p.n > 0 {
			kept = append(kept, p)
		}
	}
	return kept
}
