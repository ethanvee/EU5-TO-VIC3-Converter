package output

import (
	"fmt"
	"slices"
	"strings"

	"eu5tovic3/convert"
)

// treaties are the pacts that Victoria 3 writes as treaties: the article, the
// name the treaty gets, and whether the first country gives it to the second
// instead of both to each other.
var treaties = map[string]struct {
	name     string
	directed bool
}{
	"alliance":               {"eu5tovic3_treaty_alliance", false},
	"defensive_pact":         {"eu5tovic3_treaty_league", false},
	"guarantee_independence": {"eu5tovic3_treaty_guarantee", true},
	"military_access":        {"eu5tovic3_treaty_access", true},
}

var treatyNames = []string{
	"eu5tovic3_treaty_alliance", "Old Alliance",
	"eu5tovic3_treaty_transit", "Transit Agreement",
	"eu5tovic3_treaty_league", "Defensive League",
	"eu5tovic3_treaty_guarantee", "Guarantee of Independence",
	"eu5tovic3_treaty_access", "Right of Passage",
}

// diplomacyHistory writes the pacts and relations of the start, and the treaties.
func diplomacyHistory(w *convert.World) (diplomacy, treaty string) {
	var sb, tr strings.Builder
	sb.WriteString(bom + "DIPLOMACY = {\n")
	tr.WriteString(bom + "TREATIES = {\n")
	// one number for two countries, so one line; first, because a pact can end by it
	pairs := make([][2]string, 0, len(w.Relations))
	for k := range w.Relations {
		pairs = append(pairs, k)
	}
	slices.SortFunc(pairs, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	for i, k := range pairs {
		if i == 0 || pairs[i-1][0] != k[0] {
			fmt.Fprintf(&sb, "\tc:%s ?= {\n", k[0])
		}
		fmt.Fprintf(&sb, "\t\tset_relations = { country = c:%s value = %d }\n", k[1], w.Relations[k])
		if i == len(pairs)-1 || pairs[i+1][0] != k[0] {
			sb.WriteString("\t}\n")
		}
	}
	byFirst := map[string][]convert.Pact{}
	for _, p := range w.Pacts {
		t, isTreaty := treaties[p.Type]
		if isTreaty {
			fmt.Fprintf(&tr, "\tcreate_treaty = {\n\t\tname = %s\n\t\tfirst_country = c:%s\n\t\tsecond_country = c:%s\n\t\tis_draft = no\n\t\tentered_into_force_on = 1836.1.1\n\t\tbinding_period = { years = 5 }\n\t\tarticles_to_create = {\n", t.name, p.First, p.Second)
			if t.directed {
				fmt.Fprintf(&tr, "\t\t\t{\n\t\t\t\tarticle = %s\n\t\t\t\tsource_country = c:%s\n\t\t\t\ttarget_country = c:%s\n\t\t\t}\n", p.Type, p.First, p.Second)
			} else {
				fmt.Fprintf(&tr, "\t\t\t{ article = %s }\n", p.Type)
			}
			tr.WriteString("\t\t}\n\t}\n")
		}
		if isTreaty || p.Type == "friendship" {
			if w.Relations == nil { // Relations = allies: 60, set from both sides
				byFirst[p.First] = append(byFirst[p.First], convert.Pact{First: p.First, Second: p.Second, Type: "relations"})
				byFirst[p.Second] = append(byFirst[p.Second], convert.Pact{First: p.Second, Second: p.First, Type: "relations"})
			}
			continue
		}
		byFirst[p.First] = append(byFirst[p.First], p)
	}
	for _, a := range keys(byFirst) {
		fmt.Fprintf(&sb, "\tc:%s ?= {\n", a)
		for _, p := range byFirst[a] {
			switch p.Type {
			case "relations":
				fmt.Fprintf(&sb, "\t\tset_relations = { country = c:%s value = 60 }\n", p.Second)
			case "truce":
				fmt.Fprintf(&sb, "\t\tcreate_bidirectional_truce = {\n\t\t\tcountry = c:%s\n\t\t\tmonths = %d\n\t\t}\n", p.Second, p.Months)
			default:
				fmt.Fprintf(&sb, "\t\tcreate_diplomatic_pact = {\n\t\t\tcountry = c:%s\n\t\t\ttype = %s\n\t\t}\n", p.Second, p.Type)
			}
		}
		sb.WriteString("\t}\n")
	}
	sb.WriteString("}\n")
	tr.WriteString(transitTreaties(w.Transit))
	tr.WriteString("}\n")
	return sb.String(), tr.String()
}
