package output

import (
	"math"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/v3"
)

func TestStateLiteracy(t *testing.T) {
	cc := &convert.Country{Tag: "AAA", Literacy: 60}
	regions := map[string]map[string]*convert.RegionState{
		"S1": {"AAA": {Total: 1000, Literacy: 90}},
		"S2": {"AAA": {Total: 3000, Literacy: 50}},
		"S3": {"AAA": {Total: 1000, Literacy: -1}},
	}
	ls := stateLiteracy(cc, []string{"S1", "S2", "S3"}, regions)
	avg := (1000*ls[0] + 3000*ls[1] + 1000*ls[2]) / 5000
	if math.Abs(avg-60) > 0.1 {
		t.Fatalf("country average %.2f, want 60 (%v)", avg, ls)
	}
	if !(ls[0] > ls[2] && ls[2] > ls[1]) {
		t.Fatalf("states lost their order: %v", ls)
	}
	cc.Literacy = 99
	ls = stateLiteracy(cc, []string{"S1", "S2", "S3"}, regions)
	for _, l := range ls {
		if l > 100 {
			t.Fatalf("over 100: %v", ls)
		}
	}
}

// The schools, their law and the technologies already give education access; the
// legacy is what is missing for EU5's literacy.
func TestEducationAccess(t *testing.T) {
	game := &v3.Game{Dir: gameFiles(t, map[string]string{
		"common/laws/01_education_system.txt": `law_religious_schools = {
	group = lawgroup_education_system
	institution = institution_schools
	institution_modifier = { state_conversion_mult = 0.2 state_education_access_add = 0.1 }
}
law_private_schools = {
	group = lawgroup_education_system
	modifier = { country_institution_cost_institution_schools_mult = -0.4 }
	institution = institution_schools
	institution_modifier = { state_education_access_wealth_add = 0.005 }
}
law_terakoya = {
	group = lawgroup_education_system
	modifier = { state_education_access_add = 0.25 }
}
`,
		"common/technology/technologies/30_society.txt": `rationalism = {
	era = era_1
	modifier = { country_institution_schools_max_investment_add = 1 state_education_access_wealth_add = 0.01 }
}
academia = {
	era = era_1
	modifier = { state_education_access_wealth_add = 0.005 }
}
empiricism = {
	era = era_1
	modifier = { country_influence_mult = 0.25 state_education_access_wealth_add = 0.005 }
}
urbanization = {
	era = era_1
	modifier = { state_tax_capacity_add = 5 }
}
`,
		"common/scripted_effects/00_starting_inventions.txt": `effect_starting_technology_tier_4_tech = {
	add_technology_researched = rationalism
	add_technology_researched = urbanization
}
`})}
	wr := &writer{w: &convert.World{Game: game}}
	all := map[string]bool{"rationalism": true, "academia": true, "empiricism": true, "urbanization": true}
	for _, c := range []struct {
		what   string
		cc     *convert.Country
		access float64
		legacy int // for a state where 58% of the people can read
	}{
		{"nothing", &convert.Country{Techs: map[string]bool{}}, 0, 60},
		{"schools", &convert.Country{Techs: map[string]bool{"urbanization": true}, Laws: []string{"law_religious_schools"}, Institutions: map[string]int{"institution_schools": 2}}, 0.2, 40},
		{"private schools", &convert.Country{Techs: map[string]bool{}, Laws: []string{"law_private_schools"}, Institutions: map[string]int{"institution_schools": 2}}, 0.1, 50},
		{"a law of its own", &convert.Country{Techs: map[string]bool{}, Laws: []string{"law_terakoya"}}, 0.25, 35},
		{"technologies", &convert.Country{Techs: all}, 0.2, 40},
		{"technologies given as extras", &convert.Country{Techs: map[string]bool{"rationalism": true}, ExtraTechs: []string{"academia"}}, 0.15, 45},
		{"technologies of a tier", &convert.Country{Kind: "converted", TechTier: 4, ExtraTechs: []string{"academia"}}, 0.15, 45},
		{"almost enough", &convert.Country{Techs: map[string]bool{"rationalism": true, "academia": true}, Laws: []string{"law_religious_schools"}, Institutions: map[string]int{"institution_schools": 4}}, 0.55, 5},
		{"schools and technologies", &convert.Country{Techs: all, Laws: []string{"law_religious_schools"}, Institutions: map[string]int{"institution_schools": 4}}, 0.6, 0},
	} {
		got := wr.educationAccess(c.cc)
		if math.Abs(got-c.access) > 1e-9 {
			t.Errorf("%s: education access %.3f, want %.3f", c.what, got, c.access)
		}
		if l := educationLegacy(58, got); l != c.legacy {
			t.Errorf("%s: legacy %d, want %d", c.what, l, c.legacy)
		}
	}
}
