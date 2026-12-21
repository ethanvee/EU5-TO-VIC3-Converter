package convert

import (
	"slices"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func TestPermittedLaws(t *testing.T) {
	c := &converter{
		logf: func(string, ...any) {},
		adj:  map[string][]string{"x1": {"x9"}, "x2": {"x9"}, "x3": {"x1"}},
		tech: &v3.TechData{Laws: map[string]*v3.LawDef{
			"law_colonial_slavery":      {Group: "lawgroup_slavery"},
			"law_slave_trade":           {Group: "lawgroup_slavery", Disallowing: []string{"law_cultural_exclusion"}},
			"law_legacy_slavery":        {Group: "lawgroup_slavery"},
			"law_cultural_exclusion":    {Group: "lawgroup_citizenship"},
			"law_frontier_colonization": {Group: "lawgroup_colonization", Institution: "institution_colonial_affairs"},
			"law_no_colonial_affairs":   {Group: "lawgroup_colonization"},
		}},
		w: &World{
			Order: []string{"COL", "EMP", "EXC", "HOM", "OUT", "NEW", "TRI"},
			Countries: map[string]*Country{
				"COL": {Tag: "COL", Kind: "converted", Techs: map[string]bool{}, Laws: []string{"law_colonial_slavery"}},                           // all land incorporated
				"EMP": {Tag: "EMP", Kind: "converted", Techs: map[string]bool{}, Laws: []string{"law_colonial_slavery"}},                           // has a colony
				"EXC": {Tag: "EXC", Kind: "converted", Techs: map[string]bool{}, Laws: []string{"law_cultural_exclusion", "law_colonial_slavery"}}, // may not have slave trade
				"HOM": {Tag: "HOM", Kind: "converted", Techs: map[string]bool{}, Cultures: []string{"dutch"}, Laws: []string{"law_frontier_colonization"}, Institutions: map[string]int{"institution_colonial_affairs": 1}},
				"OUT": {Tag: "OUT", Kind: "converted", Techs: map[string]bool{}, Cultures: []string{"saxon"}, Laws: []string{"law_frontier_colonization"}, Institutions: map[string]int{"institution_colonial_affairs": 1}},
				"NEW": {Tag: "NEW", Kind: "converted", Techs: map[string]bool{}, Cultures: []string{"saxon"}, Type: "colonial", Laws: []string{"law_frontier_colonization"}},
				"TRI": {Tag: "TRI", Kind: "native", Type: "decentralized"},
			},
			ProvOwner: map[string]string{"x9": "TRI", "x1": "HOM"},
			Homelands: map[string][]string{"STATE_A": {"dutch"}},
			Regions: map[string]map[string]*RegionState{
				"STATE_A": {"HOM": {Provinces: []string{"x1"}}, "OUT": {Provinces: []string{"x2"}}, "NEW": {Provinces: []string{"x2"}}, "COL": {Provinces: []string{"x3"}}, "EXC": {Provinces: []string{"x3"}}},
				"STATE_B": {"EMP": {Provinces: []string{"x3"}, Unincorporated: true}},
			},
		},
	}
	c.permittedLaws()
	for tag, want := range map[string]string{"COL": "law_slave_trade", "EMP": "law_colonial_slavery", "EXC": "law_legacy_slavery",
		"HOM": "law_frontier_colonization", "OUT": "law_no_colonial_affairs", "NEW": "law_frontier_colonization"} {
		if got := c.w.Countries[tag].Laws; !slices.Contains(got, want) {
			t.Errorf("%s has %v, want %s", tag, got, want)
		}
	}
	if len(c.w.Countries["OUT"].Institutions) != 0 || len(c.w.Countries["HOM"].Institutions) != 1 {
		t.Errorf("institutions: OUT %v (want none), HOM %v (want colonial affairs)", c.w.Countries["OUT"].Institutions, c.w.Countries["HOM"].Institutions)
	}
}

// The Edo system rules out a professional army, so it is decided first.
func TestHierarchyBeforeArmy(t *testing.T) {
	edo := "law_intermediate_edo_system"
	c := &converter{
		logf: func(string, ...any) {},
		opt:  Options{SocietalValues: "weighted"},
		g:    &v3.Game{},
		s:    &eu5.Save{},
		w:    &World{},
		tech: &v3.TechData{Laws: map[string]*v3.LawDef{
			edo:                     {Group: "lawgroup_edo_social_system"},
			"law_professional_army": {Group: "lawgroup_army_model", Disallowing: []string{edo}},
			"law_peasant_levies":    {Group: "lawgroup_army_model"},
		}},
	}
	lm := map[string]*lawGroupRules{"lawgroup_army_model": {group: "lawgroup_army_model", laws: []*lawRule{
		{law: "law_professional_army", gov: map[string]bool{"monarchy": true}}, {law: "law_peasant_levies"}}}}
	for culture, want := range map[string][]string{"japanese": {"law_peasant_levies", edo}, "french": {"law_professional_army"}} {
		cc := &Country{Tag: "AAA", Type: "recognized", Cultures: []string{culture}, Techs: map[string]bool{}, EU5: &eu5.Country{Government: "monarchy"}}
		if got := c.lawsByVote(cc, lm, nil); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", culture, got, want)
		}
	}
}

func TestRebelNames(t *testing.T) {
	c := &converter{w: &World{Names: map[string]string{"revolutionary_rebel_country": "Revolutionaries", "PRO": "Provence", "PRO_ADJ": "Provencal", "ashca_province": "Ashca"}}}
	for _, x := range []struct{ key, base, want string }{
		{"revolutionary_rebel_country", "PRO", "Provencal Revolutionaries"},
		{"revolutionary_rebel_country", "ashca_province", "Ashca Revolutionaries"}, // a place has no adjective
		{"revolutionary_rebel_country", "XYZ", "Revolutionaries"},
		{"PRO", "", "Provence"},
	} {
		if got := c.countryName(&eu5.Country{NameKey: x.key, NameBase: x.base, Tag: "PRO"}); got != x.want {
			t.Errorf("%s of %q is called %q, want %q", x.key, x.base, got, x.want)
		}
	}
}
