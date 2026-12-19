package convert

// Acceptance from EU5 accepted and tolerated cultures (AcceptedCultures).
// Ported from Damiaan's EU5toVic3 converter (version 14).

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	AcceptedBonus  = 20 // one acceptance status step
	ToleratedBonus = 10
	// AcceptedShare is the share of a country's people an accepted culture
	// needs to become a primary culture in mode "share".
	AcceptedShare = 0.15
	maxPrimary    = 4
)

var reAcceptType = regexp.MustCompile(`(?m)^\s*country_([A-Za-z0-9_]+)_cultural_acceptance_add\s*=`)

// acceptanceTypes returns the cultures that have a cultural acceptance
// modifier type (vanilla files plus the cultures the converter creates).
func (c *converter) acceptanceTypes() map[string]bool {
	out := map[string]bool{}
	for _, f := range listTxt(filepath.Join(c.g.Dir, "common", "modifier_type_definitions")) {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, m := range reAcceptType.FindAllStringSubmatch(string(b), -1) {
			out[m[1]] = true
		}
	}
	for _, nc := range c.w.NewCultures {
		out[nc.Key] = true
	}
	return out
}

// applyAcceptedCultures sets primary cultures and acceptance modifiers from
// the EU5 accepted and tolerated cultures. Runs after the pops are built.
//
//	all (default; also any unknown value): every EU5 accepted culture is a
//	         primary culture; tolerated cultures get +10 acceptance.
//	primary: unchanged (V1.24). Up to three accepted cultures, in EU5's
//	         order, are primary cultures (countryCultures).
//	share:   accepted cultures with at least 15% of the country's people are
//	         primary; other accepted cultures get +20 acceptance, tolerated +10.
//	modifier: only the EU5 primary culture is primary; accepted +20, tolerated +10.
func (c *converter) applyAcceptedCultures() {
	mode := c.opt.AcceptedCultures
	if mode == "primary" {
		return
	}
	if mode != "share" && mode != "modifier" {
		mode = "all"
	}
	types := c.acceptanceTypes()
	nPrim, nMod, nMissing := 0, 0, 0
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		if cc == nil || cc.Kind != "converted" || cc.EU5 == nil || len(cc.Cultures) == 0 {
			continue
		}
		ec := cc.EU5
		main := c.culture(ec.PrimaryCulture)
		if main == "" {
			main = cc.Cultures[0]
		}
		// people per culture in the country
		people := map[string]float64{}
		total := 0.0
		for _, st := range c.g.StateOrder {
			if rs := c.w.Regions[st][tag]; rs != nil {
				for _, p := range rs.Pops {
					people[p.Culture] += float64(p.Size)
					total += float64(p.Size)
				}
			}
		}
		share := func(cu string) float64 {
			if total <= 0 {
				return 0
			}
			return people[cu] / total
		}
		accepted, tolerated := []string{}, []string{}
		seen := map[string]bool{main: true}
		for _, id := range ec.Accepted {
			if cu := c.culture(id); cu != "" && !seen[cu] {
				seen[cu] = true
				accepted = append(accepted, cu)
			}
		}
		for _, id := range ec.Tolerated {
			if cu := c.culture(id); cu != "" && !seen[cu] {
				seen[cu] = true
				tolerated = append(tolerated, cu)
			}
		}
		prim := []string{main}
		if mode == "all" {
			prim = append(prim, accepted...)
		}
		if mode == "share" {
			big := []string{}
			for _, cu := range accepted {
				if share(cu) >= AcceptedShare {
					big = append(big, cu)
				}
			}
			sort.SliceStable(big, func(i, j int) bool { return share(big[i]) > share(big[j]) })
			for _, cu := range big {
				if len(prim) < maxPrimary {
					prim = append(prim, cu)
				}
			}
		}
		isPrim := map[string]bool{}
		for _, cu := range prim {
			isPrim[cu] = true
		}
		cc.Acceptance = map[string]int{}
		var notes []string
		for _, cu := range accepted {
			if isPrim[cu] {
				continue
			}
			if !types[cu] {
				nMissing++
				continue
			}
			cc.Acceptance[cu] = AcceptedBonus
			notes = append(notes, cu+" +20")
		}
		for _, cu := range tolerated {
			if isPrim[cu] || cc.Acceptance[cu] > 0 {
				continue
			}
			if !types[cu] {
				nMissing++
				continue
			}
			cc.Acceptance[cu] = ToleratedBonus
			notes = append(notes, cu+" +10")
		}
		old := strings.Join(cc.Cultures, " ")
		cc.Cultures = prim
		nPrim += len(prim) - 1
		nMod += len(cc.Acceptance)
		if len(notes) > 0 || old != strings.Join(prim, " ") {
			c.report("accepted %-4s primary %s (was %s); acceptance %s", tag, strings.Join(prim, " "), old, strings.Join(notes, ", "))
		}
	}
	c.logf("Accepted cultures (%s): %d accepted cultures are primary cultures, %d get an acceptance bonus; %d without a Victoria 3 acceptance modifier type skipped.",
		mode, nPrim, nMod, nMissing)
}
