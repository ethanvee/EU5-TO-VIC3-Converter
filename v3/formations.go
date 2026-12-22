package v3

import (
	"path/filepath"
	"sort"

	"eu5tovic3/pdx"
)

// Formation is a country that can be formed (common/country_formation).
type Formation struct {
	Tag      string
	Node     *pdx.Node
	Cultures []string // of the tag's country definition: who can form it
	States   []string // the states it is made of, sorted
	// ByCulture: use_culture_states, its states are the homelands of its cultures
	ByCulture bool
	Major     bool // is_major_formation: Germany, Italy, Scandinavia and so on
	// Fraction is the part of the states a country must own
	Fraction float64
}

// defaultFormationShare is DEFAULT_STATES_REQUIRED_TO_FORM_COUNTRY.
const defaultFormationShare = 0.75

// FormationFiles reads the countries that can be formed, by file, in the
// game's order.
func (g *Game) FormationFiles() (files []string, byFile map[string][]*Formation) {
	homes := map[string][]string{} // culture -> homeland states in 1836
	for st, cs := range g.VanillaHomes {
		for _, cu := range cs {
			homes[cu] = append(homes[cu], st)
		}
	}
	byFile = map[string][]*Formation{}
	eachFile(filepath.Join(g.Dir, "common", "country_formation"), func(name string, ns []*pdx.Node) {
		files = append(files, name)
		for _, n := range ns {
			if !n.IsBlock {
				continue
			}
			f := &Formation{Tag: n.Key, Node: n, Major: n.Str("is_major_formation", "") == "yes",
				ByCulture: n.Str("use_culture_states", "") == "yes", Fraction: n.Float("required_states_fraction", defaultFormationShare)}
			if d := g.Countries[n.Key]; d != nil {
				f.Cultures = d.Cultures
			}
			states := map[string]bool{}
			switch {
			case f.ByCulture:
				for _, cu := range f.Cultures {
					for _, st := range homes[cu] {
						states[st] = true
					}
				}
			case n.Get("geographic_region") != nil:
				for st := range g.Regions[unprefix(n.Str("geographic_region", ""))] {
					states[st] = true
				}
			default:
				// CZH writes its list as STATES
				for _, key := range []string{"states", "STATES"} {
					for _, st := range n.ListOf(key) {
						states[st] = true
					}
				}
			}
			for st := range states {
				if g.States[st] != nil {
					f.States = append(f.States, st)
				}
			}
			sort.Strings(f.States)
			byFile[name] = append(byFile[name], f)
		}
	})
	return files, byFile
}
