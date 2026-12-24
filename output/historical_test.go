package output

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func oneNode(t *testing.T, s string) *pdx.Node {
	t.Helper()
	ns := pdx.Parse([]byte(s))
	if len(ns) != 1 {
		t.Fatalf("%q has %d entries", s, len(ns))
	}
	return ns[0]
}

// squeeze makes texts comparable without their line ends and tabs.
func squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }

func TestWiden(t *testing.T) {
	kin := map[string][]string{"north_german": {"eu5_saxon"}, "czech": {"eu5_bohemian"}}
	for _, c := range []struct{ in, want string }{
		{"country_has_primary_culture = cu:north_german # Germans", "OR = { country_has_primary_culture = cu:north_german country_has_primary_culture = cu:eu5_saxon } # Germans"},
		{"country_has_primary_culture = cu:south_german", "country_has_primary_culture = cu:south_german"}, // no converted culture of it
		{"country_has_primary_culture = cu:czech", "country_has_primary_culture = cu:czech"},               // not asked for
		{"cu:north_german.culture_current_fervor >= 50", "OR = { cu:north_german.culture_current_fervor >= 50 cu:eu5_saxon.culture_current_fervor >= 50 }"},
		{"add = cu:north_german.culture_current_fervor", "add = { value = 0 min = cu:north_german.culture_current_fervor min = cu:eu5_saxon.culture_current_fervor }"},
		{"add_radicals = { value = 0.1 culture = cu:north_german } next = yes", "add_radicals = { value = 0.1 culture = cu:north_german } add_radicals = { value = 0.1 culture = cu:eu5_saxon } next = yes"},
		{"add_loyalists = { value = 0.1 religion = rel:catholic }", "add_loyalists = { value = 0.1 religion = rel:catholic }"},
	} {
		if got := widen(c.in, []string{"north_german", "south_german"}, kin); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

func gameFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(bom+strings.ReplaceAll(text, "\n", "\r\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestEventFiles(t *testing.T) {
	dir := gameFiles(t, map[string]string{"a.txt": "a = {\n\tb = yes\n}\na = { b = yes }\ncu:north_german ?= { x = 1 }\n"})
	files := func() *eventFiles {
		return &eventFiles{gameDir: dir, text: map[string]string{}, crlf: map[string]bool{}}
	}
	e := files()
	e.replace("a.txt", 2, "a = { b = yes }", "c = $1")
	e.orCultures("a.txt", "north_german", 1, map[string][]string{"north_german": {"eu5_saxon"}})
	if e.err != nil || !e.crlf["a.txt"] {
		t.Fatalf("error %v, CRLF %v", e.err, e.crlf)
	}
	if want := "c = $1\nc = $1\nOR = { cu:north_german ?= { x = 1 } cu:eu5_saxon ?= { x = 1 } }\n"; e.text["a.txt"] != want {
		t.Errorf("got %q, want %q", e.text["a.txt"], want)
	}
	for what, change := range map[string]func(*eventFiles){
		"another number":  func(e *eventFiles) { e.replace("a.txt", 1, "a = { b = yes }", "") },
		"a missing file":  func(e *eventFiles) { e.replace("b.txt", 1, "a", "b") },
		"another culture": func(e *eventFiles) { e.orCultures("a.txt", "czech", 1, map[string][]string{"czech": {"eu5_bohemian"}}) },
	} {
		if e := files(); true {
			if change(e); e.err == nil || len(e.text) > 0 {
				t.Errorf("%s: no error (%v)", what, e.text)
			}
		}
	}
}

func TestEventFormation(t *testing.T) {
	wr := &writer{w: &convert.World{Formables: &convert.Formables{Kin: map[string][]string{"north_german": {"eu5_saxon"}}},
		Events: &convert.Events{CivilWar: &convert.CivilWar{Country: "Z03"}, Unifications: []*convert.Unification{{Tag: "GER", Cultures: []string{"north_german"}}, {Tag: "ITA"}}}}}
	for _, c := range []struct{ tag, in, want string }{
		{"GER", "GER = { can_be_formation_candidate = { country_rank >= rank_value:major_power is_subject = no } }",
			"GER = { can_be_formation_candidate = { OR = { country_rank >= rank_value:major_power AND = { country_rank >= rank_value:minor_power NOT = { any_country_in_german_confederation = { country_rank >= rank_value:major_power OR = { country_has_primary_culture = cu:north_german country_has_primary_culture = cu:eu5_saxon } } } } } is_subject = no } }"},
		{"ITA", "ITA = { can_be_formation_candidate = { any_country_in_italy_old = { has_technology_researched = nationalism percent = 1 } } }",
			"ITA = { can_be_formation_candidate = { any_country_in_italy_old = { has_technology_researched = nationalism percent = 0.5 } } }"},
		{"ITA", "ITA = { required_states_fraction = 0.7 }", "ITA = { required_states_fraction = 0.7 }"},
		{"FSA", "FSA = { potential = { always = yes } possible = { x = 1 } }", "FSA = { potential = { always = no } possible = { x = 1 } }"},
		{"SCA", "SCA = { potential = { always = yes } }", "SCA = { potential = { always = yes } }"},
	} {
		in := oneNode(t, c.in)
		if got := squeeze(pdx.Write([]*pdx.Node{wr.eventFormation(c.tag, in)}, 0)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.tag, got, c.want)
		}
		if got := squeeze(pdx.Write([]*pdx.Node{in}, 0)); got != c.in {
			t.Errorf("%s: the game's own node was changed: %s", c.tag, got)
		}
	}
}

const warEventsText = `acw_je_events.1 = {
	trigger = { c:CSA ?= { save_scope_as = csa_scope } c:FSA ?= { save_scope_as = fsa_scope } c:USA ?= { always = yes } }
	limit = { is_homeland = cu:dixie NOT = { is_homeland = cu:yankee } }
	limit = { is_homeland = cu:yankee NOT = { is_homeland = cu:dixie } }
	add_primary_culture = cu:afro_american
	if = { limit = { NOT = { has_variable = acw_keep_dixie } } remove_primary_culture = cu:dixie }
}
`

const warDebateText = `acw_events.1 = { trigger = { exists = c:USA c:USA = ROOT } }
acw_events.5 = {
	trigger = { any_scope_state = {
		is_slave_state = no
		is_incorporated = no
	} }
	limit = { is_slave_state = no is_incorporated = no }
}
acw_events.9 = { limit = { exists = c:USA } else = { s:STATE_DISTRICT_OF_COLUMBIA ?= { x = 1 } } }
`

func TestCivilWar(t *testing.T) {
	dir := gameFiles(t, map[string]string{
		warDebate:    warDebateText,
		warWest:      "wild_west.1 = { OR = { has_pop_culture = dixie has_pop_culture = yankee } }\n",
		warLaws:      "slavery_law_events.7 = { NOR = { c:USA ?= this has_variable = slavery_recently_abolished } }\n",
		warEvents:    warEventsText,
		warEntries:   "je_acw_war = { is_shown_in_lobby = { c:USA ?= THIS } text = dont_lose_dixie_culture is_homeland = cu:dixie culture = cu:yankee }\n",
		warAftermath: "e.1 = { exists = c:USA culture = cu:afro_american is_homeland = cu:afro_american is_homeland = cu:yankee }\n",
		warValues:    "dixie_loyalist_fraction = { value = 0 add = \"loyalist_fraction(cu:dixie)\" }\n",
	})
	e := &eventFiles{gameDir: dir, text: map[string]string{}, crlf: map[string]bool{}}
	w := &convert.CivilWar{Country: "Z03", People: "eu5_goryeo", Slaves: "eu5_maya", Seat: "STATE_CALIFORNIA", Capital: "STATE_TEXAS"}
	e.civilWar(w)
	if e.err != nil {
		t.Fatal(e.err)
	}
	for rel, want := range map[string]string{
		warEvents: `acw_je_events.1 = { trigger = { c:CSA ?= { save_scope_as = csa_scope every_scope_state = { state_region = { set_variable = eu5tovic3_seceded_state } } } ` +
			`c:FSA ?= { save_scope_as = fsa_scope every_scope_state = { state_region = { set_variable = eu5tovic3_seceded_state } } } c:Z03 ?= { always = yes } } ` +
			`limit = { has_variable = eu5tovic3_seceded_state } limit = { has_variable = eu5tovic3_seceded_state } add_primary_culture = cu:eu5_maya }`,
		warDebate: `acw_events.1 = { trigger = { exists = c:Z03 c:Z03 = ROOT } } ` +
			`acw_events.5 = { trigger = { any_scope_state = { is_slave_state = no is_capital = no } } limit = { is_slave_state = no is_capital = no } } ` +
			`acw_events.9 = { limit = { exists = c:Z03 } else = { s:STATE_CALIFORNIA ?= { x = 1 } } }`,
		warWest:      `wild_west.1 = { OR = { has_pop_culture = eu5_goryeo has_pop_culture = eu5_goryeo } }`,
		warLaws:      `slavery_law_events.7 = { NOR = { c:Z03 ?= this has_variable = slavery_recently_abolished } }`,
		warEntries:   `je_acw_war = { is_shown_in_lobby = { c:Z03 ?= THIS } text = eu5tovic3_seceded_states_back has_variable = eu5tovic3_seceded_state culture = cu:eu5_goryeo }`,
		warAftermath: `e.1 = { exists = c:Z03 culture = cu:eu5_maya has_variable = eu5tovic3_seceded_state NOT = { has_variable = eu5tovic3_seceded_state } }`,
		warValues:    `dixie_loyalist_fraction = { value = 0 add = "loyalist_fraction(cu:eu5_goryeo)" }`,
	} {
		if got := squeeze(e.text[rel]); got != want {
			t.Errorf("%s\n got %s\nwant %s", rel, got, want)
		}
	}

	cc := &convert.Country{Tag: "Z03", Name: "New Korea", Adj: "New Korean", Type: "unrecognized", Cultures: []string{"eu5_goryeo", "eu5_nahua"}, Religion: "mahayana", Capital: "STATE_CALIFORNIA"}
	def := oneNode(t, "CSA = { color = { 1 2 3 } country_type = recognized tier = kingdom cultures = { dixie } capital = STATE_VIRGINIA }")
	if got, want := squeeze(pdx.Write([]*pdx.Node{warDefinition(def, cc, w)}, 0)), "CSA = { color = { 1 2 3 } country_type = unrecognized tier = kingdom cultures = { eu5_goryeo eu5_nahua } capital = STATE_TEXAS religion = mahayana }"; got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if got, want := warNames(cc), " CSA:0 \"Confederate New Korea\"\n CSA_ADJ:0 \"Confederate New Korean\"\n FSA:0 \"Free New Korea\"\n FSA_ADJ:0 \"Free New Korean\"\n"; got != want {
		t.Errorf("names %q", got)
	}
	if f := warFlags("eu5flag_USA"); strings.Count(f, "parent = \"eu5flag_USA\"") != 2 || !balanced(f) {
		t.Errorf("flags %s", f)
	}

	// the compromise only where people vote: it gives votes itself
	const debate = "add_journal_entry = { type = je_acw_countdown }"
	for law, want := range map[string]string{
		"law_oligarchy":     debate,
		"law_autocracy":     debate,
		"law_landed_voting": debate + " add_modifier = { name = missouri_compromise years = 50 is_decaying = yes }",
	} {
		cc.Laws = []string{"law_presidential_republic", law}
		if got := squeeze(warStart(cc)); got != want {
			t.Errorf("%s starts with %s, want %s", law, got, want)
		}
	}
}

const (
	opiumText   = "opium_wars.1 = { trigger = { is_country_type = unrecognized } }\n"
	missionText = `je_chinese_missions = { possible = {
	any_neighbouring_state = { is_treaty_port = yes custom_tooltip = { text = owner_is_christian_tt owner = { religion = { has_discrimination_trait = heritage_christian } } } }
} religion = rel:protestant c:CHI ?= THIS }
je_heavenly_kingdom_main = {
	possible = { any_scope_state = { is_capital = no turmoil > 0.15 } }
	immediate = { random_scope_state = { limit = { is_capital = no turmoil > 0.15 } } }
	on_monthly_pulse = {
		random_events = {
			5 = 0
			1 = heavenly.3
		}
	}
	outcome = { trigger = { any_scope_state = { turmoil >= 0.15 } } }
}
`
	heavenText = `heavenly.1 = {
	immediate = {
		random_scope_state = {
			save_scope_as = missionary_state
			random_neighbouring_state = {
				save_scope_as = treaty_port_scope
				owner = { save_scope_as = treaty_port_owner }
			}
		}
	}
	option = {
		name = heavenly.1.a
		religion = rel:protestant target = rel:confucian culture = cu:manchu country = c:CHI
	}
}
heavenly.2 = { option = { name = heavenly.2.a x = 1 } }
heavenly.3 = {
	trigger = { any_neighbouring_state = { turmoil >= 0.10 } }
	immediate = { limit = { turmoil >= 0.10 } random_neighbouring_state = { limit = { turmoil >= 0.10 } } }
}
heavenly.4 = { immediate = {
	random_scope_state = {
		limit = {
			has_variable = cult_center
			radical_fraction = { value >= 0.15 }
		}
		save_scope_as = heavenly_kingdom_spawn
	}
} }
`
	effectsText = `other_effect = { religion = rel:protestant c:CHI ?= { x = 1 } }
assign_taiping_states = {
	culture = cu:manchu # not the court's culture
	religion = rel:protestant add_claim = c:CHI
}
create_taiping_characters = { NOT = { c:CHI ?= THIS } religion = rel:protestant }
`
	leadersText = "CHI_emperor = {\n\treligion = rel:protestant\n}\nTPG_hong = {\n\treligion = rel:protestant\n}\n"
)

func TestChinaEvents(t *testing.T) {
	events := func() *convert.Events {
		return &convert.Events{OpiumWars: &convert.OpiumWars{Country: "Z05", Recognized: true},
			Heaven: &convert.HeavenlyKingdom{Country: "Z05", Court: "eu5_wu", Faith: "eu5_quranist", Mission: "catholic"}}
	}
	files := map[string]string{opiumEvents: opiumText, opiumEntries: "je_opium_obsession = { is_shown_in_lobby = { c:CHI = THIS } }\n",
		missionEntries: missionText, missionEvents: heavenText, missionPeople: leadersText, missionEffects: effectsText,
		"localization/english/content_304_l_english.yml": "l_english:\n CHI_missionaries.1.d: \"[GetReligion('protestant').GetName] missionaries\" # note\n other: \"Nothing\"\n"}
	var log []string
	wr := &writer{root: t.TempDir(), w: &convert.World{Game: &v3.Game{Dir: gameFiles(t, files)}, Events: events()}, logf: func(f string, a ...any) { log = append(log, f) }}
	if err := wr.historicalEvents(); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(wr.root, filepath.FromSlash(rel)))
		return string(b)
	}
	if got, want := read(opiumEvents), bom+"opium_wars.1 = { trigger = { OR = {\r\n\t\t\tis_country_type = unrecognized\r\n\t\t\tc:Z05 ?= THIS\r\n\t\t} } }\r\n"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := read(opiumEntries); !strings.Contains(got, "c:Z05 = THIS") {
		t.Errorf("lobby: %s", got)
	}
	for rel, want := range map[string][]string{
		missionEntries: {"OR = { any_neighbouring_state = {", "any_country = { country_rank >= rank_value:major_power has_diplomatic_relevance = ROOT", "religion = rel:catholic c:Z05 ?= THIS"},
		missionEvents: {"limit = { NOT = { exists = scope:missionary_state } }", "save_scope_as = treaty_port_owner capital = { save_scope_as = treaty_port_scope }",
			"option = { name = heavenly.1.a religion = rel:catholic target = rel:eu5_quranist culture = cu:eu5_wu country = c:Z05 }"},
		missionPeople: {"CHI_emperor = { religion = rel:protestant } TPG_hong = { religion = rel:catholic }"},
		missionEffects: {"other_effect = { religion = rel:protestant c:CHI ?= { x = 1 } } assign_taiping_states = { culture = cu:manchu # not the court's culture " +
			"religion = rel:catholic add_claim = c:Z05 } create_taiping_characters = { NOT = { c:Z05 ?= THIS } religion = rel:catholic }"},
		hardTimesFile: {"eu5tovic3_hard_times = {", "NOT = { has_decree = decree_emergency_relief }", "has_harvest_condition = drought"},
	} {
		got := squeeze(read(rel))
		for _, s := range want {
			if !strings.Contains(got, s) {
				t.Errorf("%s: %q is not in %s", rel, s, got)
			}
		}
	}
	if got := wr.heavenTexts("english", wr.w.Events.Heaven); !strings.Contains(got, " CHI_missionaries.1.d:0 \"[GetReligion('catholic').GetName] missionaries\"\n") || strings.Contains(got, "other") {
		t.Errorf("texts %s", got)
	}
	// hard times: where the cult can start and spread, and what it does each month
	for rel, want := range map[string]string{
		missionEntries: "possible = { any_scope_state = { is_capital = no OR = { turmoil > 0.15 eu5tovic3_hard_times = yes } } } " +
			"immediate = { random_scope_state = { limit = { is_capital = no OR = { turmoil > 0.15 eu5tovic3_hard_times = yes } } } } on_monthly_pulse = { effect = { every_scope_state = {",
		missionEvents: "heavenly.2 = { option = { name = heavenly.2.a custom_tooltip = { text = eu5tovic3_relief_tt } x = 1 } } " +
			"heavenly.3 = { trigger = { any_neighbouring_state = { OR = { turmoil >= 0.10 has_variable = eu5tovic3_hard_times_var } } } " +
			"immediate = { limit = { OR = { turmoil >= 0.10 has_variable = eu5tovic3_hard_times_var } } random_neighbouring_state = { limit = { OR = { turmoil >= 0.10 has_variable = eu5tovic3_hard_times_var } } } } } " +
			"heavenly.4 = { immediate = { random_scope_state = { limit = { has_variable = cult_center radical_fraction = { value >= 0.15 } } alternative_limit = { has_variable = cult_center } save_scope_as = heavenly_kingdom_spawn } } }",
	} {
		if got := squeeze(read(rel)); !strings.Contains(got, want) {
			t.Errorf("%s: %s\nis not in %s", rel, want, got)
		}
	}
	entry := oneNode(t, read(missionEntries)[strings.Index(read(missionEntries), "je_heavenly"):])
	if pulse := entry.Get("on_monthly_pulse"); len(pulse.Get("effect").Children) != 4 || pulse.Get("random_events").Str("1", "") != "heavenly.3" || entry.Get("outcome") == nil {
		t.Errorf("the monthly pulse is %s", pdx.Write([]*pdx.Node{pulse}, 0))
	}
	def := oneNode(t, "TPG = { cultures = { han hakka } religion = protestant }")
	if got, want := squeeze(pdx.Write([]*pdx.Node{wr.rebelDefinition(def, []string{"han", "hakka", "eu5_wu"}, wr.w.Events.Heaven)}, 0)), "TPG = { cultures = { han hakka eu5_wu } religion = catholic }"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	// another version of the game: the chain whose file is different is left
	// out as a whole, the other one stays
	files[missionEvents] = "heavenly.1 = { }\n"
	log = nil
	wr = &writer{root: t.TempDir(), w: &convert.World{Game: &v3.Game{Dir: gameFiles(t, files)}, Events: events()}, logf: wr.logf}
	if err := wr.historicalEvents(); err != nil {
		t.Fatal(err)
	}
	if ev := wr.w.Events; ev.OpiumWars == nil || ev.Heaven != nil || read(opiumEvents) == "" || read(missionEntries) != "" || len(log) != 2 {
		t.Errorf("Opium Wars %v, Heavenly Kingdom %v, %q, log %q", ev.OpiumWars, ev.Heaven, read(missionEntries), log)
	}
}

func TestOpiumTariffs(t *testing.T) {
	o := &convert.OpiumWars{Country: "CHI", Seller: "BGL"}
	for _, x := range []struct {
		o         *convert.OpiumWars
		tag, want string
	}{
		{o, "CHI", "set_import_tariff_level = { goods = g:opium level = no_tariffs_or_subventions }"},
		{o, "BGL", "set_export_tariff_level = { goods = g:opium level = no_tariffs_or_subventions }"},
		{o, "RAJ", ""},
		{&convert.OpiumWars{Country: "CHI"}, "CHI", ""}, // nobody sells it opium
		{&convert.OpiumWars{Country: "CHI"}, "", ""},
		{nil, "CHI", ""},
	} {
		if got := squeeze(opiumTariffs(x.o, x.tag)); got != x.want {
			t.Errorf("%+v %s: got %q, want %q", x.o, x.tag, got, x.want)
		}
	}
}

func TestWithKin(t *testing.T) {
	got := convert.WithKin([]string{"han", "hakka"}, map[string][]string{"han": {"eu5_wu", "hakka"}, "zhuang": {"eu5_bouxcuengh"}})
	if want := []string{"han", "hakka", "eu5_wu"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Changes that belong together are made all, or not at all.
func TestTryChanges(t *testing.T) {
	dir := gameFiles(t, map[string]string{"a.txt": "a = { x = 1 }\n", "b.txt": "b = { y = 1 }\n"})
	e := changedFiles(dir, "")
	if err := e.try(func(e *eventFiles) { e.replace("a.txt", 1, "x = 1", "x = 2") }); err != nil {
		t.Fatal(err)
	}
	for what, change := range map[string]func(e *eventFiles){
		"a file that isn't there": func(e *eventFiles) {
			e.replace("a.txt", 1, "x = 2", "x = 3")
			e.get("c.txt")
		},
		"other text": func(e *eventFiles) {
			e.replace("a.txt", 1, "x = 2", "x = 3")
			e.replace("b.txt", 1, "z = 1", "z = 2")
		},
		"braces": func(e *eventFiles) {
			e.replace("a.txt", 1, "x = 2", "x = 3")
			e.replace("b.txt", 1, "y = 1 }", "y = 1")
		},
	} {
		if err := e.try(change); err == nil {
			t.Errorf("%s: no error", what)
		}
		if got := squeeze(e.get("a.txt")); got != "a = { x = 2 }" || len(e.changed()) != 1 || e.err != nil {
			t.Errorf("%s: %s, changed %v, %v", what, got, e.changed(), e.err)
		}
	}
}
