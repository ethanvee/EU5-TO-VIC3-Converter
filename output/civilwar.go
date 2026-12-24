package output

import (
	"fmt"
	"regexp"
	"strings"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
)

// The American Civil War with another country in the part of the United States
// (see convert/historical.go).
//
// In the normal game c:USA has the journal entry "The Slavery Debate" from its
// 1836 history, and its slave states leave it as c:CSA or its free states as
// c:FSA. After the war it asks what happened to "Dixie" homelands and Afro-
// American people. Here the country starts with the same entry, the states that
// left are remembered with a variable, and the two tags get its cultures. The
// events that heat up the debate and those of the war and the years after it
// are about this country as well.

const (
	warEntries   = "common/journal_entries/00_acw_entries.txt"
	warDebate    = "events/american_civil_war/acw_events.txt"
	warEvents    = "events/american_civil_war/acw_je_events.txt"
	warAftermath = "events/american_civil_war/acw_followup_events.txt"
	warWest      = "events/american_civil_war/acw_wild_west_events.txt"
	warLaws      = "events/law_events/slavery_laws.txt"
	warValues    = "common/script_values/event_values.txt"
	// seceded marks the states that left the country, for the time after the war
	seceded = "eu5tovic3_seceded_state"
)

// warTags are the countries the states that leave form.
var warTags = []string{"CSA", "FSA"}

func (e *eventFiles) civilWar(w *convert.CivilWar) {
	left := "has_variable = " + seceded
	// after the war: the states that left are the ones to rebuild, whichever
	// side they were on
	e.replace(warEvents, 1, "is_homeland = cu:yankee NOT = { is_homeland = cu:dixie }", left)
	e.replace(warEvents, 1, "is_homeland = cu:dixie NOT = { is_homeland = cu:yankee }", left)
	for _, side := range []string{"csa_scope", "fsa_scope"} {
		e.replace(warEvents, 1, "save_scope_as = "+side, "save_scope_as = "+side+"\n\t\t\t\tevery_scope_state = { state_region = { set_variable = "+seceded+" } }")
	}
	// its own people stay a primary culture, however the rebuilding goes
	e.replace(warEvents, 1, "if = { limit = { NOT = { has_variable = acw_keep_dixie } } remove_primary_culture = cu:dixie }", "")
	// both sides pour into a free state next to a slave state. In 1854 that was
	// a territory; a country that has settled its land has none
	e.replace(warDebate, 2, "is_slave_state = no is_incorporated = no", "is_slave_state = no\n\t\t\tis_capital = no")
	// the capital, when the slave states won and the country is gone
	e.replace(warDebate, 1, "s:STATE_DISTRICT_OF_COLUMBIA ?=", "s:"+w.Seat+" ?=")
	for _, rel := range []string{warEntries, warDebate, warEvents, warAftermath, warLaws} {
		e.set(rel, strings.ReplaceAll(e.get(rel), "c:USA", "c:"+w.Country))
	}
	e.set(warWest, regexp.MustCompile(`\bhas_pop_culture = (dixie|yankee)\b`).ReplaceAllLiteralString(e.get(warWest), "has_pop_culture = "+w.People))
	e.replace(warEntries, 1, "text = dont_lose_dixie_culture", "text = eu5tovic3_seceded_states_back")
	e.replace(warValues, 1, `"loyalist_fraction(cu:dixie)"`, `"loyalist_fraction(cu:`+w.People+`)"`)
	for _, rel := range []string{warEntries, warEvents, warAftermath} {
		t := e.get(rel)
		for _, r := range []struct{ old, new string }{
			{`is_homeland = cu:(dixie|afro_american)\b`, left},
			{`is_homeland = cu:yankee\b`, "NOT = { " + left + " }"},
			{`\bcu:(dixie|yankee)\b`, "cu:" + w.People},
			{`\bcu:afro_american\b`, "cu:" + w.Slaves},
		} {
			t = regexp.MustCompile(r.old).ReplaceAllLiteralString(t, r.new)
		}
		e.set(rel, t)
	}
}

// warDefinition is the country the states that leave form: with the cultures
// and religion of the country they leave.
func warDefinition(def *pdx.Node, cc *convert.Country, w *convert.CivilWar) *pdx.Node {
	n := def.Clone()
	cults := block("cultures")
	for _, cu := range cc.Cultures {
		cults.Children = append(cults.Children, &pdx.Node{Value: cu})
	}
	setChild(n, cults)
	setChild(n, val("country_type", cc.Type))
	if cc.SocialHierarchy != "" {
		setChild(n, val("social_hierarchy", cc.SocialHierarchy))
	}
	if cc.Religion != "" {
		setChild(n, val("religion", cc.Religion))
	}
	if n.Key == "CSA" {
		setChild(n, val("capital", w.Capital))
	} else {
		setChild(n, val("capital", cc.Capital))
	}
	return n
}

// warStart starts the slavery debate in the country's history. The compromise
// gives landowners and farmers extra votes. Where nobody votes, they would be the
// only voters and make a democracy of an oligarchy, so the game takes the
// compromise away with the elections (cleanup_voting_strength_modifiers), and
// such a country starts without it.
func warStart(cc *convert.Country) string {
	s := "\t\tadd_journal_entry = { type = je_acw_countdown }\n"
	if convert.Votes(cc.Laws) {
		s += "\t\tadd_modifier = {\n\t\t\tname = missouri_compromise\n\t\t\tyears = 50\n\t\t\tis_decaying = yes\n\t\t}\n"
	}
	return s
}

// warFlags are the flags of the two sides: bars with the country's own flag in
// the corner.
func warFlags(flag string) string {
	var sb strings.Builder
	sb.WriteString(bom + "# Flags of the two sides in the American Civil War (EU5 to Victoria 3 converter)\n")
	for i, colour := range []string{"red", "blue"} {
		fmt.Fprintf(&sb, "%s%s = {\n\tpattern = \"pattern_solid.tga\"\n\tcolor1 = %q\n\tcolored_emblem = {\n\t\ttexture = \"ce_tricolor_horizontal.dds\"\n\t\tcolor1 = \"white\"\n\t\tcolor2 = %q\n\t}\n\tsub = {\n\t\tparent = %q\n\t\tinstance = { scale = { 0.5 0.667 } }\n\t}\n}\n",
			reusedFlagPrefix, warTags[i], colour, colour, flag)
	}
	return sb.String()
}

// warNames are the names of the two sides.
func warNames(cc *convert.Country) string {
	name, adj := escapeLoc(cc.Name), escapeLoc(cc.Adj)
	return fmt.Sprintf(" CSA:0 \"Confederate %s\"\n CSA_ADJ:0 \"Confederate %s\"\n FSA:0 \"Free %s\"\n FSA_ADJ:0 \"Free %s\"\n", name, adj, name, adj)
}

// warTexts are the texts that name the United States' cultures or places.
func warTexts(lang string, w *convert.CivilWar) string {
	var sb strings.Builder
	add := func(key, text string) { fmt.Fprintf(&sb, " %s:0 \"%s\"\n", key, text) }
	people, slaves := "[GetCulture('"+w.People+"').GetName]", "[GetCulture('"+w.Slaves+"').GetName]"
	const (
		states  = "[Concept('concept_state', '$concept_states|q$')]"
		inc     = "[Concept('concept_incorporated_state','$concept_incorporated|q$')]"
		primary = "[Concept('concept_primary_cultures','$concept_primary_culture|q$')]"
		loyal   = "[Concept('concept_loyalist', '$concept_loyalists|q$')]"
		least   = "THIS.ScriptValue('acw_reincorporate_dixie_loyalist_min')"
	)
	add("eu5tovic3_seceded_states_back", "The states that left are part of the nation again.")
	add("acw_african_american_culture", slaves+" [concept_culture] becomes a "+primary+" of our nation.")
	add("ACW_DIXIE_STATES_HEADER", "All of these "+states+" are "+inc+" and have at least [GetPlayer.MakeScope.ScriptValue('acw_reincorporate_dixie_loyalist_min')|0v%] "+people+" "+loyal+":")
	add("ACW_DIXIE_STATES_LIST_ENTRY", "[THIS.GetState.GetName]: $concept_incorporated$: [SelectLocalization(THIS.GetState.IsIncorporated,'@green_checkmark_box!','@simple_box!')] $"+w.People+"$ $concept_loyalists$: [SelectLocalization(GreaterThanOrEqualTo_CFixedPoint(THIS.ScriptValue('dixie_loyalist_fraction'), "+least+" ),'@green_checkmark_box!','@simple_box!')] ([THIS.ScriptValue('dixie_loyalist_fraction')|%+1])")
	if lang == "english" {
		equal := "Create a system that recognizes all people of our nation, the free and the freed, as true equals."
		add("missouri_compromise", "The Slavery Compromise")
		add("acw_je_events.1.t1", "The Declaration of Secession")
		add("acw_je_events.1.t2", "The Declaration of Secession")
		add("je_acw_equality_status", equal)
		add("acw_events.2.d", "A slave belonging to [SCOPE.sCharacter('slaver_ig_leader').GetFullName] has escaped [SCOPE.sCharacter('slaver_ig_leader').GetHerHis] estate and fled to a free state. [SCOPE.sCharacter('slaver_ig_leader').GetLastName] has demanded his return, but abolitionists are calling for [SCOPE.sCharacter('slaver_ig_leader').GetHerHis] demands to be ignored.")
		add("acw_events.5.d", "Abolitionists and proponents of slavery have been pouring into [SCOPE.sState('bleeding_kansas').GetName], hoping to shape its government to their liking. Paramilitary groups have begun committing acts of violence against each other and civilians.")
		add("acw_events_5_free_state_tt", "[SCOPE.sState('bleeding_kansas').GetName] will remain a free state.")
		add("acw_events.7.t", "The Free State of [SCOPE.sState('free_state_of_county').GetName]")
		add("acw_events.9.t_1", "Independence")
		add("acw_followup_events.1.d", "A sympathizer of the recent rebellion has taken the life of [SCOPE.sCharacter('lincoln_proxy').GetFullName]. Although he was captured after the deed and his co-conspirators were exposed, the death of [SCOPE.sCharacter('lincoln_proxy').GetLastName] remains a somber end to this tragic era in our history.")
		add("acw_followup_events.5.d", "Violence against freed slaves has caused significant tension in [SCOPE.sState('supremacist_violence_state').GetName].")
		add("acw_followup_events.8.d", "Newcomers from the loyal states in [SCOPE.sState('carpetbagger_state').GetName] have been targeted by locals who denounce them as troublemakers and exploiters. Writers and orators in [SCOPE.sState('carpetbagger_home').GetName], however, have demanded that the government protect them.")
		add("acw_followup_events.8.b", "We must protect all our citizens, even if it angers some.")
	}
	return sb.String()
}
