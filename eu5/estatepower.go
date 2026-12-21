package eu5

import (
	"path/filepath"
	"strconv"
	"strings"

	"eu5tovic3/pdx"
)

// EstatePowerDefs is what EU5's game files say about estate power: the power
// each pop type gives its estate, and the modifiers to estate power (and the
// crown's power from population) that laws, privileges, reforms, advances
// and societal values give.
type EstatePowerDefs struct {
	PerPop    map[string]float64 // pop type -> power_per_pop
	PopEstate map[string]string  // pop type -> the estate its pops belong to by default
	// Mods: source -> modifier -> value. Sources are "policy:<key>",
	// "privilege:<key>", "reform:<key>", "advance:<key>", "value_left:<value>"
	// and "value_right:<value>" (a societal value's left or right modifier, at
	// a full leaning), "religion:<key>" (the religion's definition_modifier),
	// "aspect:<key>" (religious aspects), "parliament:<key>" (parliament
	// types), "building:<key>" (capital_country_modifier of a building),
	// "auto:<key>" (auto modifiers, before scaling) and "static:<key>"
	// (static modifiers: timed modifiers, character traits, ruler_adm, ...). Modifiers kept: global_<estate>_power,
	// global_estate_power, base_<estate>_power_modifier and
	// crown_power_from_population.
	Mods map[string]map[string]float64
	// CrownFromPopulation is crown_power_from_population every country has
	// (in_game/common/auto_modifiers/country.txt, country_base_values).
	CrownFromPopulation float64
}

func estatePowerKey(k string) bool {
	return k == "global_estate_power" || k == "crown_power_from_population" ||
		(strings.HasPrefix(k, "global_") && strings.HasSuffix(k, "_estate_power")) ||
		(strings.HasPrefix(k, "base_") && strings.HasSuffix(k, "_estate_power_modifier"))
}

// estateMods collects the estate power modifiers in block n.
func estateMods(n *pdx.Node) map[string]float64 {
	if n == nil {
		return nil
	}
	var out map[string]float64
	for _, c := range n.Children {
		if c.IsBlock || !estatePowerKey(c.Key) {
			continue
		}
		if f, err := strconv.ParseFloat(c.Value, 64); err == nil {
			if out == nil {
				out = map[string]float64{}
			}
			out[c.Key] += f
		}
	}
	return out
}

func loadEstatePower(roots []string) *EstatePowerDefs {
	// the DLC folders of the game hold estates, laws and privileges too
	if len(roots) > 0 {
		if dlc, _ := filepath.Glob(filepath.Join(roots[0], "dlc", "*")); len(dlc) > 0 {
			roots = append(append([]string{roots[0]}, dlc...), roots[1:]...)
		}
	}
	d := &EstatePowerDefs{PerPop: map[string]float64{}, PopEstate: map[string]string{}, Mods: map[string]map[string]float64{}}
	put := func(src string, m map[string]float64) {
		if len(m) > 0 {
			d.Mods[src] = m
		}
	}
	for _, r := range roots {
		common := filepath.Join(r, "in_game", "common")
		walkScript(filepath.Join(common, "pop_types"), func(ns []*pdx.Node) {
			for _, n := range ns {
				if !n.IsBlock || n.Key == "" {
					continue
				}
				d.PerPop[n.Key] = n.Float("power_per_pop", 0)
				for _, c := range n.Children {
					// the estate without conditions is the pop type's own
					if c.IsBlock && strings.HasSuffix(c.Key, "_estate") && len(c.Children) == 0 {
						d.PopEstate[n.Key] = c.Key
					}
				}
			}
		})
		walkScript(filepath.Join(common, "laws"), func(ns []*pdx.Node) {
			for _, law := range ns {
				for _, p := range law.Kids() {
					if p.IsBlock {
						put("policy:"+p.Key, estateMods(p.Get("country_modifier")))
					}
				}
			}
		})
		walkScript(filepath.Join(common, "estate_privileges"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("privilege:"+n.Key, estateMods(n.Get("country_modifier")))
			}
		})
		walkScript(filepath.Join(common, "government_reforms"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("reform:"+n.Key, estateMods(n.Get("country_modifier")))
			}
		})
		walkScript(filepath.Join(common, "advances"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("advance:"+n.Key, estateMods(n))
			}
		})
		walkScript(filepath.Join(common, "societal_values"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("value_left:"+n.Key, estateMods(n.Get("left_modifier")))
				put("value_right:"+n.Key, estateMods(n.Get("right_modifier")))
			}
		})
		walkScript(filepath.Join(common, "auto_modifiers"), func(ns []*pdx.Node) {
			for _, n := range ns {
				if n.Key == "country_base_values" {
					if f := n.Float("crown_power_from_population", 0); f != 0 {
						d.CrownFromPopulation = f
					}
				} else {
					put("auto:"+n.Key, estateMods(n))
				}
			}
		})
		walkScript(filepath.Join(common, "religions"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("religion:"+n.Key, estateMods(n.Get("definition_modifier")))
			}
		})
		walkScript(filepath.Join(common, "religious_aspects"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("aspect:"+n.Key, estateMods(n.Get("modifier")))
			}
		})
		walkScript(filepath.Join(common, "parliament_types"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("parliament:"+n.Key, estateMods(n.Get("modifier")))
			}
		})
		walkScript(filepath.Join(common, "building_types"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("building:"+n.Key, estateMods(n.Get("capital_country_modifier")))
			}
		})
		walkScript(filepath.Join(r, "main_menu", "common", "static_modifiers"), func(ns []*pdx.Node) {
			for _, n := range ns {
				put("static:"+n.Key, estateMods(n))
			}
		})
	}
	return d
}
