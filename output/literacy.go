package output

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// What people do because they can read (LiteracyEffects = adapted; the part that
// can read is worked out in convert/literacy.go).
//
// Victoria 3 has a yardstick of its own for literacy, expected_literacy_rate_year:
// a fifth of the people until 1856, and from then on a hundredth more every year.
// A world in which 75% can read from the first day is as far as that yardstick in
// 1911. The game's rules make such people want a better life, join political
// movements and follow agitators, so in a 50-year test game the converted world
// had 58 revolutions in the last ten years, and 13% of its people were radicals.
//
// The literacy itself stays, and so does what it is good for, like the most a
// country can put into research. Only these rules change:
//
//   - the standard of living that people expect because they can read: as much at
//     the start as in a normal game. The technologies that raise it still do.
//   - how much that counts for political movements: it grows along the yardstick,
//     until it is the same as in the normal game.
//   - how often new agitators turn up, and how much research the computer's
//     countries want before they have enough universities. These are fixed numbers
//     that can't follow the years, so they are as in the first fifty years of a
//     normal game.
//
// Cultural fervor stays as it is, although it feeds on literacy as well: the way
// to Germany opens at a fervor of 40, which the Germans of the test reached in
// 1856. If literacy counted along the yardstick there too, it would have been
// about 1875. The movements for the unification of Germany, Italy and Yugoslavia
// stay for the same reason.

const (
	normalReaders = 0.20 // the yardstick at the start
	earlyReaders  = 0.30 // about its average over the first fifty years

	codeModifiers  = "common/static_modifiers/00_code_static_modifiers.txt"
	movementValues = "common/script_values/movement_values.txt"
	gameDefines    = "common/defines/00_defines.txt"
	aiDefines      = "common/defines/00_ai.txt"

	expectedFromReading = "state_expected_sol_from_literacy"
	readingWeight       = "eu5tovic3_literacy_weight"
)

// movementFiles are the political movements that people join because they can read.
var movementFiles = []string{
	"common/political_movements/00_ideological_movements.txt",
	"common/political_movements/02_cultural_movement.txt",
	"common/political_movements/04_country_specific_ideological_movements.txt",
	"common/political_movements/05_slave_revolt_movements.txt",
}

// literacyEffects writes the changed rules. It runs after the historical events,
// which may have changed some of the same files.
func (wr *writer) literacyEffects() error {
	readers := wr.w.Readers
	if readers <= normalReaders || wr.w.Game == nil || wr.w.Game.Dir == "" {
		return nil
	}
	all := changedFiles(wr.w.Game.Dir, wr.root)
	var done []string
	part := func(what string, change func(e *eventFiles)) bool {
		if err := all.try(change); err != nil {
			wr.logf("Literacy effects: %s stay as in the normal game, because its files are not as expected (%v). Another version of Victoria 3?", what, err)
			return false
		}
		done = append(done, what)
		return true
	}
	part("expectations", func(e *eventFiles) { e.lowerExpectations(readers) })
	if part("political movements", func(e *eventFiles) { e.weighReaders() }) {
		if err := wr.write("common/script_values/zz_eu5tovic3_literacy.txt", bom+weightValue(readers)); err != nil {
			return err
		}
	}
	if readers > earlyReaders {
		var defines, d string
		if part("agitators", func(e *eventFiles) { d = e.fewerAgitators(readers) }) {
			defines += d
		}
		if part("the computer's universities", func(e *eventFiles) { d = e.enoughResearch(readers) }) {
			defines += d
		}
		if defines != "" {
			if err := wr.write("common/defines/zz_eu5tovic3_literacy.txt", bom+"# LiteracyEffects = adapted (EU5 to Victoria 3 converter)\n"+defines); err != nil {
				return err
			}
		}
	}
	if len(done) > 0 {
		wr.logf("LiteracyEffects = adapted: %.0f%% of the people can read at the start, %.0f%% in a normal game. What that stirs up starts as strong as there: %s.",
			readers*100, normalReaders*100, strings.Join(done, ", "))
	}
	return wr.writeChanged(all)
}

// lowerExpectations makes people expect as much for being able to read as they
// do at the start of a normal game.
func (e *eventFiles) lowerExpectations(readers float64) {
	was := e.number(codeModifiers, "base_values", expectedFromReading)
	now := math.Round(was*normalReaders/readers*100) / 100
	e.within(codeModifiers, "base_values", func(s string) string {
		return regexp.MustCompile(`(`+expectedFromReading+`\s*=\s*)-?[\d.]+`).ReplaceAllString(s, "${1}"+fmtParam(now)+" # "+fmtParam(was)+" in the normal game (EU5 to Victoria 3 converter)")
	})
	// two rules use this number for how far the times are with the right to
	// vote; for them it stays the same
	for _, rel := range []string{movementFiles[0], movementValues} {
		e.replace(rel, 1, "value = owner.modifier:"+expectedFromReading, "value = owner.modifier:"+expectedFromReading+" add = "+fmtParam(was-now))
	}
}

// Every movement says it like this:
// multiply = { desc = "POP_LITERACY" value = literacy_rate add = 0.10 }
var byReading = regexp.MustCompile(`(desc = "POP_LITERACY"\s+value = literacy_rate)(\s+)(add = )`)

func (e *eventFiles) weighReaders() {
	for _, rel := range movementFiles {
		t := e.get(rel)
		if !byReading.MatchString(t) {
			e.fail("%s: no movement asks who can read", rel)
			return
		}
		e.set(rel, byReading.ReplaceAllString(t, "${1}${2}multiply = "+readingWeight+"${2}${3}"))
	}
}

// weightValue is how much being able to read counts for political movements: the
// yardstick against the part of the people that could read at the start.
func weightValue(readers float64) string {
	per := func(v float64) string { return strconv.FormatFloat(v/readers, 'f', 5, 64) }
	return fmt.Sprintf(`# LiteracyEffects = adapted (EU5 to Victoria 3 converter)

# How much being able to read counts for political movements. %.0f%% of the people
# could read at the start. The game counts on 20%% until 1856, and on a hundredth
# more every year after that (expected_literacy_rate_year). This is that number
# divided by the %.0f%%.
%s = {
	value = year
	subtract = 1836
	multiply = %s
	min = %s
	max = 1
}
`, readers*100, readers*100, readingWeight, per(0.01), per(normalReaders))
}

// fewerAgitators is the define for how many years it takes until a new agitator
// turns up in a country where everybody can read. In between the game goes by the
// literacy of the country.
func (e *eventFiles) fewerAgitators(readers float64) string {
	const years = "AGITATOR_EXPECTED_SPAWN_INTERVAL_%d_LITERACY"
	none := e.number(gameDefines, "NCharacters", fmt.Sprintf(years, 0))
	everybody := e.number(gameDefines, "NCharacters", fmt.Sprintf(years, 100))
	return fmt.Sprintf("NCharacters = {\n\t"+years+" = %.2f # %s in the normal game\n}\n", 100, none-(none-everybody)*earlyReaders/readers, fmtParam(everybody))
}

// enoughResearch are the defines for when a computer player has enough
// universities: as many as it would build with the ceiling for research of a
// normal game. A country can still use more.
func (e *eventFiles) enoughResearch(readers float64) string {
	const most = "country_weekly_innovation_max_add"
	base, reading := e.number(codeModifiers, "base_values", most), e.number(codeModifiers, "country_literacy_rate", most)
	part := (base + reading*earlyReaders) / (base + reading*readers)
	var sb strings.Builder
	sb.WriteString("NAI = {\n")
	for _, k := range []string{"MONEY_SPENDING_INNOVATION_DESIRED_THRESHOLD", "MONEY_SPENDING_INNOVATION_EXCESSIVE_THRESHOLD"} {
		was := e.number(aiDefines, "NAI", k)
		fmt.Fprintf(&sb, "\t%s = %.2f # %s in the normal game\n", k, was*part, fmtParam(was))
	}
	return sb.String() + "}\n"
}
