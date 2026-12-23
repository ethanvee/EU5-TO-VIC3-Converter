package output

import (
	"fmt"
	"strings"

	"eu5tovic3/convert"
)

// transitTreaties lets landlocked countries trade through a neighbour's ports,
// as Switzerland may through France in vanilla.
func transitTreaties(ps []convert.Pact) string {
	var sb strings.Builder
	for _, p := range ps {
		fmt.Fprintf(&sb, "\tcreate_treaty = {\n\t\tname = eu5tovic3_treaty_transit\n\t\tfirst_country = c:%s\n\t\tsecond_country = c:%s\n\t\tis_draft = no\n\t\tentered_into_force_on = 1836.1.1\n\t\tbinding_period = { years = 10 }\n\t\tarticles_to_create = {\n\t\t\t{\n\t\t\t\tarticle = transit_rights\n\t\t\t\tsource_country = c:%s\n\t\t\t\ttarget_country = c:%s\n\t\t\t}\n\t\t}\n\t}\n",
			p.First, p.Second, p.First, p.Second)
	}
	return sb.String()
}

// startingTrade is what the trade centers import and export when the game
// begins. lines are sorted by state and country.
func startingTrade(lines []convert.TradeLine) string {
	var sb strings.Builder
	sb.WriteString(bom + "TRADE = {\n")
	for i, l := range lines {
		newState := i == 0 || lines[i-1].State != l.State
		if newState {
			fmt.Fprintf(&sb, "\ts:%s = {\n", l.State)
		}
		if newState || lines[i-1].Country != l.Country {
			fmt.Fprintf(&sb, "\t\tregion_state:%s = {\n", l.Country)
		}
		what, n := "add_imports", l.Units
		if n < 0 {
			what, n = "add_exports", -n
		}
		fmt.Fprintf(&sb, "\t\t\tsg:%s = { %s = %d }\n", l.Good, what, n)
		lastOfState := i == len(lines)-1 || lines[i+1].State != l.State
		if lastOfState || lines[i+1].Country != l.Country {
			sb.WriteString("\t\t}\n")
		}
		if lastOfState {
			sb.WriteString("\t}\n")
		}
	}
	sb.WriteString("}\n")
	return sb.String()
}
