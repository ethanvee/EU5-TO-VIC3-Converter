package output

import (
	"fmt"
	"strings"

	"eu5tovic3/convert"
)

// Turtle Island, the union of the Native nations of North America (see
// convert/historical.go).
//
// In the normal game a country with a Native American primary culture can
// proclaim it. After that it can annex, without a war, any country in North
// America that likes it and has such a culture too. The game's texts say what
// that is meant for: "the indigenous nation that borders us" joins, to resist
// "the colonizing powers". In a converted world EU5's accepted cultures are
// primary cultures as well, so colonies qualify, and even the colony of another
// country could be annexed. Here a country's main culture has to be Native
// American, and the subjects of others stay out of it.

const (
	turtleEntry   = "common/journal_entries/00_turtle_island.txt"
	turtleButtons = "common/scripted_buttons/turtle_island_buttons.txt"
	nativeFile    = "common/scripted_triggers/zz_eu5tovic3_native_nations.txt"
	nativeTexts   = " eu5tovic3_native_nation_tt:0 \"Its main [concept_culture] is Native American\"\n"
)

func (e *eventFiles) turtleIsland() {
	e.replace(turtleEntry, 2, "any_primary_culture = { has_discrimination_trait_group = heritage_group_indigenous_american }", "eu5tovic3_native_nation = yes")
	e.replace(turtleButtons, 2, "relations:root >= 25", "relations:root >= 25 eu5tovic3_joins_turtle_island = yes")
}

// nativeTriggers are the conditions for Turtle Island. The game can't tell which
// primary culture is the main one. So all of them have to be Native American,
// except in the countries the converter knows, and in Turtle Island itself: it
// takes over a culture of every country that joins.
func nativeTriggers(n *convert.NativeNations) string {
	var sb strings.Builder
	sb.WriteString("# Turtle Island (EU5 to Victoria 3 converter)\n\n" +
		"# for a country: its main culture is Native American\n" +
		"eu5tovic3_native_nation = {\n\tcustom_tooltip = {\n\t\ttext = eu5tovic3_native_nation_tt\n\t\tOR = {\n\t\t\tc:TIS ?= this\n")
	for _, tag := range n.Mixed {
		fmt.Fprintf(&sb, "\t\t\tc:%s ?= this\n", tag)
	}
	sb.WriteString("\t\t\tNOT = {\n\t\t\t\tany_primary_culture = {\n\t\t\t\t\tNOT = { has_discrimination_trait_group = heritage_group_indigenous_american }\n\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n}\n\n" +
		"# for a country: it can join Turtle Island (root) without a war\n" +
		"eu5tovic3_joins_turtle_island = {\n\teu5tovic3_native_nation = yes\n\tOR = {\n\t\tis_subject = no\n\t\tis_subject_of = root\n\t}\n}\n")
	return sb.String()
}
