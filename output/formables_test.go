package output

import (
	"reflect"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func flat(n *pdx.Node) string { return strings.Join(strings.Fields(pdx.Write([]*pdx.Node{n}, 0)), " ") }

func TestFormationNode(t *testing.T) {
	src := pdx.ParseString(`ITA = { use_culture_states = yes required_states_fraction = 0.7 ai_will_do = { has_technology_researched = nationalism }
 possible = { OR = { country_has_primary_culture = cu:north_italian country_has_primary_culture = cu:maltese } }
 can_be_unification_target = { NAND = { country_has_primary_culture = cu:north_italian c:KUK ?= this } } }`)[0]
	before := flat(src)
	n := &v3.Formation{Tag: "ITA", Node: src, ByCulture: true, States: []string{"STATE_A", "STATE_B"}, Fraction: 0.7}
	got := flat(formationNode(n, map[string][]string{"north_italian": {"eu5_lombard", "eu5_tuscan"}}, []string{"ZZZ"}, 6))
	want := `ITA = { states = { STATE_A STATE_B } required_states_fraction = 0.7 ai_will_do = { has_technology_researched = nationalism NOR = { c:ZZZ ?= this } NOT = { any_scope_state = { is_incorporated = yes count >= 7 } } }` +
		` possible = { OR = { OR = { country_has_primary_culture = cu:north_italian country_has_primary_culture = cu:eu5_lombard country_has_primary_culture = cu:eu5_tuscan } country_has_primary_culture = cu:maltese } }` +
		` can_be_unification_target = { NAND = { OR = { country_has_primary_culture = cu:north_italian country_has_primary_culture = cu:eu5_lombard country_has_primary_culture = cu:eu5_tuscan } c:KUK ?= this } } }`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if flat(src) != before {
		t.Error("the vanilla formation changed")
	}
	// computer countries never form it: nothing to limit
	never := &v3.Formation{Tag: "HRE", Node: pdx.ParseString(`HRE = { states = { STATE_A } ai_will_do = { always = no } }`)[0], States: []string{"STATE_A"}}
	if s := flat(formationNode(never, nil, []string{"ZZZ"}, 3)); s != "HRE = { states = { STATE_A } ai_will_do = { always = no } }" {
		t.Errorf("HRE: %s", s)
	}
}

func TestFormableDef(t *testing.T) {
	wr := &writer{w: &convert.World{Formables: &convert.Formables{Kin: map[string][]string{"north_german": {"eu5_saxon"}}}}}
	def := &v3.CountryDef{Tag: "GER", Cultures: []string{"north_german", "south_german"}, Node: pdx.ParseString(`GER = { cultures = { north_german south_german } capital = STATE_A }`)[0]}
	n := wr.formableDef(def)
	if !reflect.DeepEqual(n.ListOf("cultures"), []string{"north_german", "south_german", "eu5_saxon"}) || n.Get("valid_as_home_country_for_separatists").Str("always", "") != "no" {
		t.Errorf("Germany: %s", flat(n))
	}
	// without converted cultures the definition stays as it is
	other := &v3.CountryDef{Tag: "GEO", Cultures: []string{"georgian"}, Node: pdx.ParseString(`GEO = { cultures = { georgian } }`)[0]}
	if wr.formableDef(other) != other.Node {
		t.Error("Georgia changed")
	}
}
