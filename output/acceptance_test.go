package output

import (
	"eu5tovic3/convert"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAcceptanceModifiers(t *testing.T) {
	w := &convert.World{Order: []string{"AAA", "BBB"}, Countries: map[string]*convert.Country{
		"AAA": {Tag: "AAA", Acceptance: map[string]int{"eu5_basque": 10, "eu5_aragonese": 20}},
		"BBB": {Tag: "BBB"},
	}}
	root := t.TempDir()
	wr := &writer{root: root, w: w, logf: func(string, ...any) {}}
	if err := wr.acceptanceModifiers(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "common", "static_modifiers", "zz_eu5tovic3_acceptance.txt"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	want := "eu5tovic3_acceptance_aaa = {\n\ticon = \"gfx/interface/icons/timed_modifier_icons/modifier_flag_positive.dds\"\n" +
		"\tcountry_eu5_aragonese_cultural_acceptance_add = 20\n\tcountry_eu5_basque_cultural_acceptance_add = 10\n}"
	if !strings.Contains(s, want) || strings.Contains(s, "_bbb") {
		t.Errorf("got:\n%s", s)
	}
	loc, err := os.ReadFile(filepath.Join(root, "localization", "english", "eu5tovic3_acceptance_l_english.yml"))
	if err != nil || !strings.Contains(string(loc), "eu5tovic3_acceptance_aaa:0 \"Accepted Cultures of the Past\"") {
		t.Errorf("localisation: %v %s", err, loc)
	}
	// nothing to write: no files
	empty := t.TempDir()
	wr = &writer{root: empty, w: &convert.World{Order: []string{"BBB"}, Countries: map[string]*convert.Country{"BBB": {Tag: "BBB"}}}, logf: func(string, ...any) {}}
	if err := wr.acceptanceModifiers(); err != nil {
		t.Fatal(err)
	}
	if ents, _ := os.ReadDir(empty); len(ents) != 0 {
		t.Errorf("files written without acceptance: %v", ents)
	}
}
