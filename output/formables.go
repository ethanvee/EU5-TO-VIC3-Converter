package output

import (
	"strconv"
	"strings"

	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

// Countries that can be formed (FormableCountries = eu5; see convert/formables.go).

func val(key, value string) *pdx.Node { return &pdx.Node{Key: key, Op: "=", Value: value} }

func block(key string, children ...*pdx.Node) *pdx.Node {
	return &pdx.Node{Key: key, Op: "=", IsBlock: true, Children: children}
}

// formableDef is a nation's country definition with the converted cultures that
// can form it. Separatists don't start such a nation, as in vanilla for Romania
// and Byzantium: a revolt of one culture would become "Germany".
func (wr *writer) formableDef(def *v3.CountryDef) *pdx.Node {
	cults := wr.w.Formables.Cultures(def.Cultures)
	if len(cults) == len(def.Cultures) {
		return def.Node
	}
	n := def.Node.Clone()
	list := block("cultures")
	for _, cu := range cults {
		list.Children = append(list.Children, &pdx.Node{Value: cu})
	}
	setChild(n, list)
	if n.Get("valid_as_home_country_for_separatists") == nil {
		n.Children = append(n.Children, block("valid_as_home_country_for_separatists", val("always", "no")))
	}
	return n
}

// countryFormations writes the formation of every country that can be formed.
func (wr *writer) countryFormations() error {
	f := wr.w.Formables
	if f == nil {
		return nil
	}
	head := "# Vanilla's countries that can be formed, changed by the EU5 to Victoria 3 converter (FormableCountries = eu5):\n" +
		"# cultures from EU5 count as the vanilla culture they are closest to, homelands of cultures are vanilla's states,\n" +
		"# and computer countries keep their name when they held the land from the start or are much bigger.\n"
	for _, file := range f.Files {
		var nodes []*pdx.Node
		for _, n := range f.ByFile[file] {
			if wr.w.Countries[n.Tag] != nil {
				nodes = append(nodes, n.Node)
				continue
			}
			nodes = append(nodes, wr.eventFormation(n.Tag, formationNode(n, f.Kin, f.Holders[n.Tag], f.AIStateLimit(n))))
		}
		if err := wr.write("common/country_formation/"+file, bom+head+pdx.Write(nodes, 0)); err != nil {
			return err
		}
	}
	return nil
}

// formationNode is a formation with its culture conditions widened, its states
// as a list and the limits for computer countries.
func formationNode(n *v3.Formation, kin map[string][]string, holders []string, limit int) *pdx.Node {
	out := widenCultures(n.Node, kin)
	if n.ByCulture && len(n.States) > 0 {
		for i, ch := range out.Children {
			if ch.Key == "use_culture_states" {
				list := block("states")
				for _, st := range n.States {
					list.Children = append(list.Children, &pdx.Node{Value: st})
				}
				out.Children[i] = list
			}
		}
	}
	if ai := out.Get("ai_will_do"); ai != nil && ai.Str("always", "") != "no" && limit > 0 {
		if len(holders) > 0 {
			nor := block("NOR")
			for _, tag := range holders {
				nor.Children = append(nor.Children, &pdx.Node{Key: "c:" + tag, Op: "?=", Value: "this"})
			}
			ai.Children = append(ai.Children, nor)
		}
		ai.Children = append(ai.Children, block("NOT", block("any_scope_state", val("is_incorporated", "yes"), &pdx.Node{Key: "count", Op: ">=", Value: strconv.Itoa(limit + 1)})))
	}
	return out
}

// widenCultures copies a script block; where it asks for a vanilla primary
// culture, the converted cultures that count as it will do as well.
func widenCultures(n *pdx.Node, kin map[string][]string) *pdx.Node {
	if n.Key == "country_has_primary_culture" && !n.IsBlock {
		cu, ok := strings.CutPrefix(n.Value, "cu:")
		if ks := kin[cu]; ok && len(ks) > 0 {
			or := block("OR", n.Clone())
			for _, k := range ks {
				or.Children = append(or.Children, &pdx.Node{Key: n.Key, Op: n.Op, Value: "cu:" + k})
			}
			return or
		}
	}
	c := n.Clone()
	for i, ch := range c.Children {
		c.Children[i] = widenCultures(ch, kin)
	}
	return c
}
