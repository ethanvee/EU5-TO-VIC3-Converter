package output

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/v3"
)

// destinyGame are the passages of the game's files that the chains change.
var destinyGame = map[string]string{
	destinyDecision: `manifest_destiny = {

	is_shown = {
		exists = c:USA
	}
	when_taken = {
		s:STATE_CALIFORNIA = {
			add_claim = ROOT
		}
	}
}
`,
	strategyFile: `ai_strategy_default = {
	if = {
		limit = {
			has_variable = monroe_doctrine
		}
		add = 100
		if = {
			limit = {
				scope:region = sr:region_pacific_coast
			}
			add = 900
		}
	}
}
`,
	railwayEntry: `je_trans_continental_railway = {
	is_shown_when_inactive = {
		NOT = { has_global_variable = trans_continental_done }
		owns_entire_state_region = STATE_NEW_YORK
		any_scope_state = {
			state_region = s:STATE_NEBRASKA
		}
	}
	possible = {
		has_technology_researched = railways
		owns_entire_state_region = STATE_NEBRASKA
		owns_entire_state_region = STATE_CALIFORNIA
	}
	outcome = {
		trigger = {
			any_scope_state = {
				state_region = s:STATE_NEBRASKA
				has_building = building_railway
			}
			any_scope_state = {
				state_region = s:STATE_WYOMING
				has_building = building_railway
			}
			any_scope_state = {
				state_region = s:STATE_UTAH
				has_building = building_railway
			}
			any_scope_state = {
				state_region = s:STATE_NEVADA
				has_building = building_railway
			}
			any_scope_state = {
				state_region = s:STATE_CALIFORNIA
				has_building = building_railway
			}
		}
	}
}
`,
	railwayEvents: `major_railways.2 = {
	immediate = {
		random_scope_state = {
			limit = {
				state_region = s:STATE_CALIFORNIA
			}
			save_scope_as = california_scope
		}
	}
}
`,
	railwayBuilding: `building_railway = {
	limit = {
		owner = {
			has_journal_entry = je_trans_continental_railway
		}
		OR = {
			state_region = s:STATE_NEBRASKA
			state_region = s:STATE_WYOMING
			state_region = s:STATE_UTAH
			state_region = s:STATE_NEVADA
			state_region = s:STATE_CALIFORNIA
		}
	}
}
`,
}

func newKorea() *convert.Destiny {
	return &convert.Destiny{Country: "Z03", People: "eu5_goryeo", From: "west", Frontier: []string{"STATE_UTAH", "STATE_NEBRASKA"}, Beyond: []string{"STATE_LOUISIANA"},
		Regions: []string{"region_great_plains", "region_pacific_coast"}, Focus: "region_great_plains", ForSale: []string{"STATE_LOUISIANA", "STATE_NEBRASKA"},
		Route: []string{"STATE_CALIFORNIA", "STATE_ARIZONA", "STATE_TEXAS"}}
}

// destinyMod writes the files for it; the result reads one of them.
func destinyMod(t *testing.T, files map[string]string, d *convert.Destiny) (read func(string) string, log *[]string) {
	log = &[]string{}
	wr := &writer{root: t.TempDir(), w: &convert.World{Game: &v3.Game{Dir: gameFiles(t, files)}, Events: &convert.Events{Destiny: d}}, logf: func(f string, a ...any) { *log = append(*log, f) }}
	if err := wr.historicalEvents(); err != nil {
		t.Fatal(err)
	}
	return func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(wr.root, filepath.FromSlash(rel)))
		return strings.TrimPrefix(string(b), bom)
	}, log
}

func TestDestiny(t *testing.T) {
	d := newKorea()
	read, _ := destinyMod(t, destinyGame, d)
	claim := func(st string) string {
		return "s:STATE_" + st + " = { if = { limit = { any_scope_state = { NOT = { owner = ROOT } } } add_claim = ROOT } } "
	}
	for rel, want := range map[string]string{
		destinyDecision: "manifest_destiny = { is_shown = { eu5tovic3_destiny_country = yes NOT = { has_variable = manifested_destiny } } " +
			"possible = { is_subject = no has_technology_researched = nationalism OR = { has_interest_marker_in_region = sr:region_great_plains has_interest_marker_in_region = sr:region_pacific_coast } } " +
			"when_taken = { if = { limit = { eu5tovic3_frontier_won = yes } trigger_event = { id = eu5tovic3_destiny.1 } } else = { add_journal_entry = { type = je_eu5tovic3_destiny_frontier } } " +
			"if = { limit = { eu5tovic3_beyond_won = yes } trigger_event = { id = eu5tovic3_destiny.2 } } else = { add_journal_entry = { type = je_eu5tovic3_destiny_beyond } } " +
			"ig:ig_landowners ?= { add_modifier = { name = ig_manifest_destiny days = normal_modifier_time } } ig:ig_intelligentsia ?= { add_modifier = { name = ig_manifest_destiny days = normal_modifier_time multiplier = -1 } } " +
			claim("UTAH") + claim("NEBRASKA") + claim("LOUISIANA") + "set_variable = manifested_destiny } ai_chance = { value = 10 } }",
		strategyFile: "ai_strategy_default = { if = { limit = { has_variable = monroe_doctrine } add = 100 if = { limit = { scope:region = sr:region_great_plains } add = 900 } } }",
		railwayEntry: "je_trans_continental_railway = { is_shown_when_inactive = { NOT = { has_global_variable = trans_continental_done } OR = { eu5tovic3_destiny_country = yes " +
			"AND = { any_scope_state = { state_region = s:STATE_CALIFORNIA is_coastal = yes } any_scope_state = { state_region = s:STATE_TEXAS is_coastal = yes } } } } " +
			"possible = { has_technology_researched = railways any_scope_state = { state_region = s:STATE_CALIFORNIA is_coastal = yes } any_scope_state = { state_region = s:STATE_ARIZONA } any_scope_state = { state_region = s:STATE_TEXAS is_coastal = yes } } " +
			"outcome = { trigger = { any_scope_state = { state_region = s:STATE_CALIFORNIA has_building = building_railway is_coastal = yes } " +
			"any_scope_state = { state_region = s:STATE_ARIZONA has_building = building_railway } any_scope_state = { state_region = s:STATE_TEXAS has_building = building_railway is_coastal = yes } } } }",
		railwayBuilding: "building_railway = { limit = { owner = { has_journal_entry = je_trans_continental_railway } OR = { state_region = s:STATE_CALIFORNIA state_region = s:STATE_ARIZONA state_region = s:STATE_TEXAS } } }",
	} {
		if got := squeeze(read(rel)); got != want {
			t.Errorf("%s\n got %s\nwant %s", rel, got, want)
		}
	}
	if squeeze(read(railwayEvents)) != squeeze(destinyGame[railwayEvents]) {
		t.Error("the event is in California, as in the normal game")
	}
	for rel, want := range map[string]string{
		"common/scripted_triggers/": "eu5tovic3_destiny_country = { OR = { c:Z03 ?= this has_variable = eu5tovic3_destiny } }",
		"common/journal_entries/":   "je_eu5tovic3_destiny_beyond = {",
		"common/script_values/":     "divide = 260 }",
		"events/": "option = { name = manifest_destiny.1.a default_option = yes s:STATE_LOUISIANA = { if = { limit = { NOT = { is_homeland = cu:eu5_goryeo } } " +
			"add_homeland = cu:eu5_goryeo } } } }",
	} {
		if got := squeeze(read(rel + destinyFile)); !strings.Contains(got, want) {
			t.Errorf("%s: no %q in\n%s", rel, want, got)
		}
	}
	if got := squeeze(read("events/" + destinyFile)); strings.Count(got, "months = 60") != 2 {
		t.Errorf("both pay or get the money for five years:\n%s", got)
	}

	// a country from elsewhere, whose railway ends in another state
	d = newKorea()
	d.Route = []string{"STATE_OREGON", "STATE_IDAHO", "STATE_NEW_YORK"}
	read, _ = destinyMod(t, destinyGame, d)
	if got := read(railwayEvents); !strings.Contains(got, "state_region = s:STATE_OREGON") || strings.Contains(got, "STATE_CALIFORNIA") {
		t.Errorf("the event is where the railway ends:\n%s", got)
	}
}

// TestDestinyComplete: every text, trigger, effect, value and event the new
// files use is there, whatever goals are left, and nothing is there for nothing.
func TestDestinyComplete(t *testing.T) {
	vanilla := map[string]bool{}
	for _, k := range strings.Fields("alaska.2.a alaska.3.a alaska.3.b manifest_destiny.1.a je_standard_completion_header je_standard_on_completion_header je_standard_completion_conclusion_desc " +
		"je_standard_failure_conclusion_desc JOURNAL_ENTRY_TIMEOUT JOURNAL_ENTRY_ON_TIMEOUT JOURNAL_ENTRY_TIMEOUT_CONCLUSION_DESC") {
		vanilla[k] = true
	}
	textRe := regexp.MustCompile(`\b(?:title|desc|flavor|text|custom_tooltip|header|effect_header|conclusion_desc)\s*=\s*"?([\w.]+)"?|option = \{\s*name = ([\w.]+)`)
	ownRe := regexp.MustCompile(`\b(?:je_)?eu5tovic3_\w+(?:\.\d+)?\b`)
	defRe := regexp.MustCompile(`(?m)^((?:je_)?eu5tovic3_\w+(?:\.\d+)?) = \{`)
	setRe := regexp.MustCompile(`(?:set_variable = (?:\{ name = )?|save_scope_as = )(eu5tovic3_\w+)`)
	for name, change := range map[string]func(*convert.Destiny){
		"both":                func(*convert.Destiny) {},
		"from the east":       func(d *convert.Destiny) { d.From = "east" },
		"from Canada":         func(d *convert.Destiny) { d.From, d.Route = "canada", nil },
		"only the frontier":   func(d *convert.Destiny) { d.Beyond = nil },
		"only what is behind": func(d *convert.Destiny) { d.Frontier = nil },
		"nothing to claim":    func(d *convert.Destiny) { d.Frontier, d.Beyond, d.Regions, d.Focus = nil, nil, nil, "" },
	} {
		d := newKorea()
		change(d)
		read, _ := destinyMod(t, destinyGame, d)
		texts := destinyTexts(d)
		for _, line := range strings.Split(strings.TrimSuffix(texts, "\n"), "\n") {
			if !regexp.MustCompile(`^ [\w.]+:0 ".+"$`).MatchString(line) || strings.Contains(line, "%!") || strings.Contains(line, "%s") {
				t.Errorf("%s: bad text %q", name, line)
			}
		}
		all, defined := read(destinyDecision)+read(railwayEntry), map[string]bool{"eu5tovic3_destiny": true}
		for rel := range destinyOwn(d) {
			text := read(rel)
			if text == "" || !balanced(text) || strings.Contains(text, "%!") {
				t.Errorf("%s: %s is not written well:\n%s", name, rel, text)
			}
			all += "\n" + text
			for _, m := range defRe.FindAllStringSubmatch(text, -1) {
				if defined[m[1]] {
					t.Errorf("%s: %s is there twice", name, m[1])
				}
				defined[m[1]] = true
				shown := strings.Contains(rel, "/static_modifiers/") || strings.Contains(rel, "/journal_entries/") || strings.Contains(rel, "/scripted_buttons/")
				if shown && !strings.Contains(texts, " "+m[1]+":0 ") || strings.HasPrefix(m[1], "je_") && !strings.Contains(texts, " "+m[1]+"_reason:0 ") {
					t.Errorf("%s: no name or explanation for %s", name, m[1])
				}
			}
		}
		for _, m := range setRe.FindAllStringSubmatch(all, -1) {
			defined[m[1]] = true
		}
		for _, m := range textRe.FindAllStringSubmatch(all, -1) {
			if k := m[1] + m[2]; !vanilla[k] && !strings.Contains(texts, " "+k+":0 ") {
				t.Errorf("%s: no text for %s", name, k)
			}
		}
		for _, k := range ownRe.FindAllString(all, -1) {
			if !defined[k] && !strings.Contains(texts, " "+k+":0 ") {
				t.Errorf("%s: %s is used but not defined", name, k)
			}
		}
		if n := strings.Count(all, "\tcan_revolution_inherit = yes\n"); n != strings.Count(all, "\nje_eu5tovic3_") {
			t.Errorf("%s: %d entries stay when a revolution wins", name, n)
		}
		for _, k := range []string{"frontier", "beyond"} {
			has := k == "frontier" && d.Frontier != nil || k == "beyond" && d.Beyond != nil
			if strings.Contains(all, "eu5tovic3_"+k+"_won") != has || strings.Contains(all, "je_eu5tovic3_destiny_"+k) != has {
				t.Errorf("%s: %s is there: %v", name, k, !has)
			}
		}
		if d.Frontier == nil && d.Beyond == nil && (read(destinyDecision) != "" || read(strategyFile) != "") {
			t.Errorf("%s: a decision or a plan without claims", name)
		}
	}
}

// TestDestinyNames: the names of the two steps suit the land that is left.
func TestDestinyNames(t *testing.T) {
	for _, x := range []struct {
		from, frontier, want string
	}{
		{"west", "STATE_NEBRASKA", "The Great Plains|The Mississippi"}, {"west", "STATE_UTAH", "The West|The Mississippi"},
		{"east", "STATE_NEBRASKA", "The Great Plains|To the Pacific"}, {"canada", "STATE_ALBERTA", "The Prairies|To the Pacific"},
	} {
		d := newKorea()
		d.From, d.Frontier = x.from, []string{x.frontier}
		texts, names := destinyTexts(d), strings.Split(x.want, "|")
		for i, k := range []string{"frontier", "beyond"} {
			if want := " je_eu5tovic3_destiny_" + k + ":0 \"$manifest_destiny$: " + names[i] + "\"\n"; !strings.Contains(texts, want) {
				t.Errorf("from %s with %s: no %q", x.from, x.frontier, want)
			}
		}
	}
}

func TestDestinyOtherVersion(t *testing.T) {
	without := func(rel string) map[string]string {
		out := map[string]string{}
		for k, v := range destinyGame {
			out[k] = v
		}
		out[rel] = "something_else = { }\n"
		return out
	}
	// the decision isn't there: no claims, but the rest stays
	d := newKorea()
	read, log := destinyMod(t, without(destinyDecision), d)
	if d.Frontier != nil || d.Beyond != nil || read(destinyDecision) != "" || read(strategyFile) != "" || read(railwayEntry) == "" || len(*log) != 2 ||
		!strings.Contains(read("common/journal_entries/"+destinyFile), "je_eu5tovic3_louisiana_purchase = {") {
		t.Errorf("%+v, log %q", d, *log)
	}
	// the railway's files differ: that stays the game's own
	d = newKorea()
	read, log = destinyMod(t, without(railwayBuilding), d)
	if d.Route != nil || read(railwayEntry) != "" || read(railwayEvents) != "" || read(destinyDecision) == "" || len(*log) != 2 {
		t.Errorf("%+v, log %q", d, *log)
	}
}
