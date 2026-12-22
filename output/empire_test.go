package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func TestEmpireRule(t *testing.T) {
	src := "# Root = Country\ncan_form_power_bloc = {\n\tcountry_can_form_power_bloc = yes\n}\n\ncan_lead_power_bloc = {\n\tcountry_rank >= rank_value:major_power\n}\n\n# Root = Power Bloc\nis_weak_power_bloc = {\n\tpower_bloc_is_weak = yes\n}\nother = {\n\tcan_lead_power_bloc = yes\n}\n"
	want := "# Root = Country\ncan_form_power_bloc = {\n\tcountry_can_form_power_bloc = yes\n}\n\n" +
		"can_lead_power_bloc = {\n\tOR = {\n\t\tAND = {\n\t\t\tcountry_rank >= rank_value:major_power\n\t\t}\n\t\tpower_bloc ?= { has_identity = identity:identity_eu5tovic3_empire }\n\t}\n}\n\n" +
		"# Root = Power Bloc\nis_weak_power_bloc = {\n\tpower_bloc_is_weak = yes\n\tNOT = { has_identity = identity:identity_eu5tovic3_empire }\n}\nother = {\n\tcan_lead_power_bloc = yes\n}\n"
	if got := empireRule(src); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEmpirePowerBloc(t *testing.T) {
	game := t.TempDir()
	rules := filepath.Join(game, "common", "scripted_rules")
	if err := os.MkdirAll(rules, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(rules, "00_scripted_rules.txt"), []byte(bom+"can_lead_power_bloc = {\r\n\tcountry_rank >= rank_value:major_power\r\n}\r\n"), 0o644)
	os.WriteFile(filepath.Join(rules, "01_other.txt"), []byte("other = {\r\n\talways = yes\r\n}\r\n"), 0o644)

	e := &convert.Empire{Leader: "POL", Members: []string{"BAV", "SAX"}, Size: 5, Color: [3]int{178, 148, 89}, Founded: "962.2.2", Authority: 1, Principle: "principle_sacred_civics_1", OneFaith: true}
	wr := &writer{root: t.TempDir(), w: &convert.World{Empire: e, Game: &v3.Game{Dir: game}}}
	if err := wr.empirePowerBloc(); err != nil {
		t.Fatal(err)
	}
	read := func(f string) string {
		b, err := os.ReadFile(filepath.Join(wr.root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(b), bom) || strings.Contains(string(b), "\r") {
			t.Errorf("%s: no byte order mark, or Windows line ends", f)
		}
		return strings.TrimPrefix(string(b), bom)
	}

	h := pdx.ParseString(read("common/history/power_blocs/zz_eu5tovic3_power_blocs.txt"))
	want := "POWER_BLOCS = { c:BAV ?= { add_modifier = { name = eu5tovic3_imperial_prince years = 5 is_decaying = yes } } c:SAX ?= { add_modifier = { name = eu5tovic3_imperial_prince years = 5 is_decaying = yes } } c:POL ?= { create_power_bloc = { name = EU5TOVIC3_HOLY_ROMAN_EMPIRE map_color = { 178 148 89 } founding_date = 962.2.2 identity = identity_eu5tovic3_empire principle = principle_eu5tovic3_empire_1 member = c:BAV member = c:SAX }" +
		" if = { limit = { has_dlc_feature = power_bloc_features } power_bloc = { add_principle = principle_sacred_civics_1 } } } }"
	if got := flat(h[0]); len(h) != 1 || got != want {
		t.Errorf("history\n got %s\nwant %s", got, want)
	}

	// the tie of the princes: only a lower resistance to the emperor's leverage
	tie := pdx.ParseString(read("common/static_modifiers/zz_eu5tovic3_empire.txt"))
	if len(tie) != 1 || tie[0].Key != princeModifier || len(tie[0].Children) != 2 || tie[0].Float("country_leverage_resistance_mult", 0) != -0.75 {
		t.Errorf("modifier of the princes: %v", tie)
	}

	// the identity: the principles, texts and rule all name the same one
	id := pdx.ParseString(read("common/power_bloc_identities/zz_eu5tovic3_identities.txt"))
	if len(id) != 1 || id[0].Key != empireIdentity {
		t.Fatalf("identity: %d entries", len(id))
	}
	if m := id[0].Get("power_bloc_modifier"); m.Str("power_bloc_leader_can_force_state_religion_bool", "") != "yes" || m.Get("power_bloc_cohesion_per_member_add") != nil {
		t.Errorf("modifier %s", flat(m))
	}
	coh := id[0].Get("cohesion").GetAll("add")
	var why []string
	for _, a := range coh {
		why = append(why, a.Str("desc", ""))
	}
	if got := strings.Join(why, " "); got != "POWER_BLOC_COHESION_BASE EU5TOVIC3_COHESION_LEGITIMACY POWER_BLOC_COHESION_WORST_LEADER_RELATIONS EU5TOVIC3_COHESION_OTHER_FAITH EU5TOVIC3_COHESION_NEW_MEMBERS" {
		t.Errorf("cohesion: %s", got)
	}
	if v := coh[4].Str("value", ""); v != "5" {
		t.Errorf("members at the start: %s", v)
	}
	group := pdx.ParseString(read("common/power_bloc_principle_groups/zz_eu5tovic3_principle_groups.txt"))
	if len(group) != 1 || group[0].Str("unlocking_identity", "") != empireIdentity || group[0].Str("primary_for_identity", "") != empireIdentity {
		t.Errorf("principle group %v", group)
	}
	principles := pdx.ParseString(read("common/power_bloc_principles/zz_eu5tovic3_principles.txt"))
	var names []string
	for _, p := range principles {
		names = append(names, p.Key)
	}
	if got, want := strings.Join(names, " "), strings.Join(group[0].ListOf("levels"), " "); got != want {
		t.Errorf("principles %s, the group has %s", got, want)
	}
	rule := read("common/scripted_rules/00_scripted_rules.txt")
	if !strings.Contains(rule, "power_bloc ?= { has_identity = identity:"+empireIdentity+" }") {
		t.Errorf("rule\n%s", rule)
	}
	if _, err := os.Stat(filepath.Join(wr.root, "common", "scripted_rules", "01_other.txt")); err == nil {
		t.Error("a rule file without changes was copied")
	}
	for _, lang := range languages {
		text := read("localization/" + lang + "/eu5tovic3_empire_l_" + lang + ".yml")
		for _, key := range append([]string{empireName, princeModifier, princeModifier + "_desc", empireIdentity, empireIdentity + "_desc", empireGroup, empireGroup + "_desc", "EU5TOVIC3_COHESION_LEGITIMACY", "EU5TOVIC3_COHESION_OTHER_FAITH", "EU5TOVIC3_COHESION_NEW_MEMBERS"}, strings.Fields(strings.Join(names, "_desc ")+"_desc")...) {
			if !strings.Contains(text, "\n "+key+":0 \"") {
				t.Errorf("%s has no %s", lang, key)
			}
		}
	}

	// an Empire of many faiths under a strong emperor
	e.OneFaith, e.Principle, e.Authority = false, "", 3
	if s := empireKind(e); strings.Contains(s, "religion") || strings.Contains(s, "%!") {
		t.Errorf("many faiths:\n%s", s)
	}
	if s := empireHistory(e); !strings.Contains(s, "\t\tpower_bloc = {\n\t\t\tadd_principle = principle_eu5tovic3_empire_3\n\t\t}\n") || strings.Contains(s, "has_dlc_feature") {
		t.Errorf("strong emperor:\n%s", s)
	}

	// no Empire, no files
	none := &writer{root: t.TempDir(), w: &convert.World{}}
	if err := none.empirePowerBloc(); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(none.root); len(left) != 0 {
		t.Errorf("files without an Empire: %v", left)
	}
}
