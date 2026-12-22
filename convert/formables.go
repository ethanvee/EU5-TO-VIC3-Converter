package convert

import (
	"fmt"
	"slices"
	"strings"

	"eu5tovic3/v3"
)

// FormableCountries = eu5 (the default): nations such as Germany, Great Britain
// and Al-Andalus can be formed by countries with cultures from EU5.
//
// In Victoria 3 a country can form a nation when it shares a primary culture
// with it (the cultures in the nation's country definition). With one culture
// per EU5 culture almost nobody does: 66 countries of one test game had a
// German culture, yet none could form Germany, because "bavarian" and
// "prussian" are not north_german or south_german.
//
//   - A converted culture now counts as the vanilla culture it is made from, in
//     the definitions of nations that don't exist at the start and in the
//     conditions of the formation (Italy asks for an Italian culture).
//   - The land a nation is made of stays that of the normal game. Some nations
//     ask for the homelands of their cultures; those become a list of the
//     states these are in 1836, because converted cultures live elsewhere too.
//   - Computer countries keep their name when they hold a nation's land from the
//     start (the player can form it), and never turn into a nation a third of
//     their size: an empire from Morocco to Persia doesn't become Romania.
//
// FormableCountries = vanilla leaves nations to Victoria 3's own cultures.

const (
	// kinPeople: a converted culture without a country of its own counts for a
	// nation from this many people
	kinPeople = 100_000
	// aiFormationSize: the most incorporated states a computer country may have,
	// times the states of the nation it forms
	aiFormationSize = 3
)

// Formables is what the mod changes about countries that can be formed.
type Formables struct {
	Files  []string
	ByFile map[string][]*v3.Formation
	Kin    map[string][]string // vanilla culture -> the converted cultures that count as it
	// Holders: countries that hold enough of a nation's land at the start
	Holders map[string][]string
}

// AIStateLimit is the most incorporated states a computer country may have to
// form f.
func (f *Formables) AIStateLimit(n *v3.Formation) int { return aiFormationSize * len(n.States) }

// Cultures are the cultures that can form a nation: the ones given and the
// converted cultures that count as them.
func (f *Formables) Cultures(vanilla []string) []string { return WithKin(vanilla, f.Kin) }

// WithKin adds the converted cultures that count as these vanilla ones.
func WithKin(vanilla []string, kin map[string][]string) []string {
	out := slices.Clone(vanilla)
	for _, cu := range vanilla {
		for _, k := range kin[cu] {
			if !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// kinCultures are, for each vanilla culture, the converted cultures that count
// as it: those made from it with a country of their own or enough people.
func (c *converter) kinCultures() map[string][]string {
	people, main := map[string]int{}, map[string]bool{}
	for _, regs := range c.w.Regions {
		for tag, r := range regs {
			for _, p := range r.Pops {
				people[p.Culture] += p.Size
			}
			if cc := c.w.Countries[tag]; cc != nil {
				for _, cu := range cc.Cultures {
					main[cu] = true
				}
			}
		}
	}
	kin := map[string][]string{}
	for _, nc := range c.w.NewCultures {
		if main[nc.Key] || people[nc.Key] >= kinPeople {
			kin[nc.Base] = append(kin[nc.Base], nc.Key)
		}
	}
	for _, ks := range kin {
		slices.Sort(ks)
	}
	return kin
}

func (c *converter) formables() {
	if c.opt.FormableCountries == "vanilla" {
		return
	}
	f := &Formables{Kin: c.kinCultures(), Holders: map[string][]string{}}
	f.Files, f.ByFile = c.g.FormationFiles()
	if len(f.Files) == 0 {
		return
	}
	states := map[string]map[string]bool{} // country -> its states
	for st, regs := range c.w.Regions {
		for tag := range regs {
			if states[tag] == nil {
				states[tag] = map[string]bool{}
			}
			states[tag][st] = true
		}
	}
	share := func(cc *Country, cults []string) bool {
		return slices.ContainsFunc(cc.Cultures, func(cu string) bool { return slices.Contains(cults, cu) })
	}
	nations, more, able, was := 0, 0, map[string]bool{}, map[string]bool{}
	for _, file := range f.Files {
		for _, n := range f.ByFile[file] {
			if len(states[n.Tag]) > 0 {
				if cc := c.w.Countries[n.Tag]; cc != nil {
					c.report("formable %s: exists at the start (%s)", n.Tag, cc.Name)
				}
				continue
			}
			cults := f.Cultures(n.Cultures)
			now, before := 0, 0
			for _, tag := range sortedKeys(states) {
				cc := c.w.Countries[tag]
				if cc == nil {
					continue
				}
				if share(cc, n.Cultures) {
					before++
					was[tag] = true
				}
				if !share(cc, cults) {
					continue
				}
				now++
				able[tag] = true
				held := 0
				for _, st := range n.States {
					if states[tag][st] {
						held++
					}
				}
				if held > 0 && float64(held) >= n.Fraction*float64(len(n.States))-1e-9 {
					f.Holders[n.Tag] = append(f.Holders[n.Tag], tag)
				}
			}
			nations++
			if now > before {
				more++
			}
			line := fmt.Sprintf("formable %s: %d states, %.0f%% needed; cultures %s; %d countries share one (%d with Victoria 3's own cultures)", n.Tag, len(n.States), 100*n.Fraction, strings.Join(cults, " "), now, before)
			if h := f.Holders[n.Tag]; len(h) > 0 {
				line += "; hold the land at the start, so the computer doesn't form it: " + strings.Join(h, " ")
			}
			c.report("%s", line)
		}
	}
	c.w.Formables = f
	c.logf("FormableCountries = eu5: %d of the %d nations that can be formed are open to more countries, because cultures from EU5 count as the Victoria 3 culture they are closest to; %d countries share a culture with a nation (%d with Victoria 3's own cultures only). Computer countries that hold a nation's land from the start keep their name (%d nations; report: formable lines).",
		more, nations, len(able), len(was), len(f.Holders))
}
