package convert

import (
	"fmt"
	"slices"
	"strings"

	"eu5tovic3/eu5"
)

// Unions, leagues and guarantees of EU5 (Unions = eu5).
//
// The countries of a union have one ruler. Victoria 3 has the same: a personal
// union, in which the junior partner is a subject with its own subjects and
// laws, that is ruled by the monarch of the other and follows it to war. It
// lasts as long as both are monarchies. Leagues and marriage unions, whose
// members always defend each other, become defensive pacts, and who guarantees
// another country in EU5 goes on doing so. Which is which stands in
// data/official/diplomatic_map.txt.

// treatyTech is the technology Victoria 3 wants for these treaties.
const treatyTech = "international_relations"

// subjectTypes are Victoria 3's kinds of subjects (common/subject_types):
// whether one can have subjects of its own, and whether it can start its own
// diplomatic plays, without which rivalries and alliances end at once.
var subjectTypes = map[string]struct{ subjects, plays bool }{
	"puppet": {}, "vassal": {}, "crown_land": {},
	"colony": {subjects: true}, "personal_union": {subjects: true},
	"protectorate": {true, true}, "tributary": {true, true}, "dominion": {true, true}, "chartered_company": {true, true},
}

// idleSubjects are the countries that can't start diplomatic plays.
func (c *converter) idleSubjects() map[string]bool {
	out := map[string]bool{}
	for _, p := range c.w.Pacts {
		if t, subject := subjectTypes[p.Type]; subject && !t.plays {
			out[p.Second] = true
		}
	}
	return out
}

// crowns gives the senior partner of every junior one.
func (c *converter) crowns() map[string]string {
	out := map[string]string{}
	for _, p := range c.w.Pacts {
		if p.Type == "personal_union" {
			out[p.Second] = p.First
		}
	}
	return out
}

// readUnions adds the junior partners of EU5's unions to its subjects, before
// anything looks at those: they share a market and a realm with their senior
// partner like any other. The laws keep their members monarchies.
func (c *converter) readUnions() {
	if c.opt.Unions == "off" {
		return
	}
	over := map[int64]int64{}
	for _, r := range c.s.Subjects {
		over[r.Second] = r.First
	}
	c.sharedCrown = map[int64]bool{}
	unions, partners, others := 0, 0, 0
	for _, o := range c.s.Organizations {
		if o.Type != "union" {
			continue
		}
		senior := o.Senior
		if senior < 0 {
			senior = o.Leader
		}
		if c.s.Countries[senior] == nil {
			continue
		}
		before := partners
		for _, m := range o.Members {
			if m == senior || c.s.Countries[m] == nil {
				continue
			}
			// a subject follows its overlord, and an overlord isn't its subject's junior partner
			_, subject := over[m]
			if x, ok := over[senior]; subject || ok && x == m {
				others++
				continue
			}
			over[m] = senior
			c.sharedCrown[m], c.sharedCrown[senior] = true, true
			c.s.Subjects = append(c.s.Subjects, eu5.Relation{First: senior, Second: m, Kind: "personal_union"})
			partners++
		}
		if partners > before {
			unions++
		}
	}
	if partners+others > 0 {
		c.logf("Unions: %d countries share their king with %d others, which become their junior partners in a personal union; %d more have another overlord or are one, and stay with that.", unions, partners, others)
	}
}

// unionHolds: Victoria 3 ends a personal union at once unless both are
// monarchies, the junior partner is no great power and the senior partner is
// not itself a subject that can't have any.
func (c *converter) unionHolds(senior, junior string) bool {
	a, b := c.w.Countries[senior], c.w.Countries[junior]
	monarchy := func(cc *Country) bool {
		return slices.Contains(cc.Laws, "law_monarchy") && !slices.Contains(cc.Laws, "law_bakufu")
	}
	if !monarchy(a) || !monarchy(b) || b.EU5 != nil && b.EU5.GreatPower {
		return false
	}
	for _, p := range c.w.Pacts {
		if t, subject := subjectTypes[p.Type]; subject && p.Second == senior && !t.subjects {
			return false
		}
	}
	return true
}

// buildTreaties turns EU5's leagues, marriage unions, guarantees, rights of
// passage and embargoes into treaties and pacts, as far as Victoria 3 allows
// them: not next to an alliance, not for subjects, and only with the technology.
func (c *converter) buildTreaties(kinds map[string]string) {
	if c.opt.Unions == "off" {
		return
	}
	over := c.overlords()
	bound := map[[2]string]bool{} // an alliance, a defensive pact or overlord and subject
	for _, p := range c.w.Pacts {
		if _, subject := subjectTypes[p.Type]; subject || p.Type == "alliance" {
			bound[[2]string{p.First, p.Second}], bound[[2]string{p.Second, p.First}] = true, true
		}
	}
	free := func(a, b string) bool {
		if a == b || bound[[2]string{a, b}] {
			return false
		}
		for _, o := range []string{a, b} {
			if cc := c.w.Countries[o]; cc == nil || cc.Type == "decentralized" || over[o] != "" || !c.techsOf(cc)[treatyTech] {
				return false
			}
		}
		return true
	}
	made := map[string][]string{}
	sign := func(a, b, t string) {
		c.w.Pacts = append(c.w.Pacts, Pact{First: a, Second: b, Type: t})
		made[t] = append(made[t], a+"-"+b)
	}
	missed := 0
	for _, o := range c.s.Organizations {
		if kinds[o.Type] != "defensive_pact" {
			continue
		}
		for i, m := range o.Members {
			for _, n := range o.Members[i+1:] {
				a, b := c.eu5ToTag[m], c.eu5ToTag[n]
				if !free(a, b) {
					missed++
					continue
				}
				sign(a, b, "defensive_pact")
				bound[[2]string{a, b}], bound[[2]string{b, a}] = true, true
			}
		}
	}
	people := c.countryPeople()
	for _, r := range c.s.OneWay {
		a, b := c.eu5ToTag[r.First], c.eu5ToTag[r.Second]
		switch t := kinds[r.Kind]; t {
		case "guarantee_independence": // only the greater can guarantee the smaller
			if !free(a, b) || people[a] <= people[b] {
				missed++
				continue
			}
			sign(a, b, t)
		case "military_access":
			if !free(a, b) {
				missed++
				continue
			}
			sign(a, b, t)
		case "embargo":
			if !free(a, b) || !c.techsOf(c.w.Countries[a])["international_trade"] {
				missed++
				continue
			}
			sign(a, b, t)
		}
	}
	var parts []string
	for _, t := range []struct{ key, name string }{{"defensive_pact", "defensive pacts from leagues and marriage unions"},
		{"guarantee_independence", "guarantees of independence"}, {"military_access", "rights of passage"}, {"embargo", "embargoes"}} {
		if len(made[t.key]) > 0 {
			parts = append(parts, fmt.Sprintf("%d %s (%s)", len(made[t.key]), t.name, strings.Join(made[t.key], ", ")))
		}
	}
	if len(parts) > 0 || missed > 0 {
		if len(parts) == 0 {
			parts = []string{"none"}
		}
		c.logf("Treaties: %s; %d more don't fit Victoria 3 (already allies, a subject, natives, the smaller guaranteeing the greater, or without International Relations).", strings.Join(parts, "; "), missed)
	}
}
