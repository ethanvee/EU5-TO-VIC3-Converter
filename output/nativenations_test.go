package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/v3"
)

const (
	turtleEntryText = `je_unite_the_nations = {
	is_shown_in_lobby = {
		NOT = { is_country_type = decentralized }
		any_primary_culture = {
			has_discrimination_trait_group = heritage_group_indigenous_american
		}
	}
	is_shown_when_inactive = {
		any_primary_culture = {
			has_discrimination_trait_group = heritage_group_indigenous_american
		}
	}
}
`
	turtleButtonsText = `je_unite_the_nations_offer_confederation_button = {
	possible = {
		any_country = {
			is_adjacent_to_country = root
			relations:root >= 25
		}
	}
	effect = {
		ordered_country = {
			limit = {
				NOT = {
					this = root
				}
				relations:root >= 25
			}
		}
		annex = scope:to_be_annexed
	}
}
`
)

func TestTurtleIsland(t *testing.T) {
	files := map[string]string{turtleEntry: turtleEntryText, turtleButtons: turtleButtonsText}
	var log []string
	write := func(ev *convert.Events) func(string) string {
		wr := &writer{root: t.TempDir(), w: &convert.World{Game: &v3.Game{Dir: gameFiles(t, files)}, Events: ev}, logf: func(f string, a ...any) { log = append(log, f) }}
		if err := wr.historicalEvents(); err != nil {
			t.Fatal(err)
		}
		return func(rel string) string {
			b, _ := os.ReadFile(filepath.Join(wr.root, filepath.FromSlash(rel)))
			return strings.TrimPrefix(string(b), bom)
		}
	}
	read := write(&convert.Events{Native: &convert.NativeNations{Mixed: []string{"Z2B"}}})
	for rel, want := range map[string]string{
		turtleEntry: `je_unite_the_nations = { is_shown_in_lobby = { NOT = { is_country_type = decentralized } eu5tovic3_native_nation = yes } ` +
			`is_shown_when_inactive = { eu5tovic3_native_nation = yes } }`,
		turtleButtons: `je_unite_the_nations_offer_confederation_button = { possible = { any_country = { is_adjacent_to_country = root ` +
			`relations:root >= 25 eu5tovic3_joins_turtle_island = yes } } effect = { ordered_country = { limit = { NOT = { this = root } ` +
			`relations:root >= 25 eu5tovic3_joins_turtle_island = yes } } annex = scope:to_be_annexed } }`,
	} {
		if got := squeeze(read(rel)); got != want {
			t.Errorf("%s\n got %s\nwant %s", rel, got, want)
		}
	}
	triggers := read(nativeFile)
	if want := `eu5tovic3_native_nation = { custom_tooltip = { text = eu5tovic3_native_nation_tt OR = { c:TIS ?= this c:Z2B ?= this ` +
		`NOT = { any_primary_culture = { NOT = { has_discrimination_trait_group = heritage_group_indigenous_american } } } } } }`; !strings.Contains(squeeze(triggers), want) || !balanced(triggers) {
		t.Errorf("triggers\n%s", triggers)
	}
	if want := `eu5tovic3_joins_turtle_island = { eu5tovic3_native_nation = yes OR = { is_subject = no is_subject_of = root } }`; !strings.Contains(squeeze(triggers), want) {
		t.Errorf("triggers\n%s", triggers)
	}

	// another version of the game: everything about it stays as it is
	files[turtleButtons] = "je_unite_the_nations_offer_confederation_button = { }\n"
	log = nil
	ev := &convert.Events{Native: &convert.NativeNations{}}
	read = write(ev)
	if ev.Native != nil || read(turtleEntry) != "" || read(nativeFile) != "" || len(log) != 2 {
		t.Errorf("%+v, %q, log %q", ev.Native, read(turtleEntry), log)
	}
}
