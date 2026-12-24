package convert

import (
	"slices"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func electionsConverter(mode string) *converter {
	laws := map[string]*v3.LawDef{}
	for g, ls := range map[string]map[string]int{
		"lawgroup_governance_principles": {"law_monarchy": 0, "law_theocracy": -25, "law_presidential_republic": 100, "law_parliamentary_republic": 100},
		"lawgroup_distribution_of_power": {"law_autocracy": -100, "law_oligarchy": -50, "law_landed_voting": -25, "law_wealth_voting": 0, "law_census_voting": 50},
		"lawgroup_free_speech":           {"law_right_of_assembly": 50, "law_censorship": 0},
	} {
		for l, p := range ls {
			laws[l] = &v3.LawDef{Group: g, Progressiveness: p}
		}
	}
	for _, l := range append([]string{"law_presidential_republic", "law_parliamentary_republic"}, votingLaws...) {
		if laws[l] != nil {
			laws[l].Techs = []string{"democracy"}
		}
	}
	laws["law_parliamentary_republic"].Disallowing = []string{"law_autocracy"}
	return &converter{logf: func(string, ...any) {}, opt: Options{DataDir: "../data", SocietalValues: "weighted", Elections: mode},
		tech: &v3.TechData{Laws: laws}, g: &v3.Game{}, s: &eu5.Save{}, w: &World{}}
}

func TestElections(t *testing.T) {
	const favorCommoners = "dop_favor_the_commoners"
	for _, x := range []struct {
		name, gov, succession  string
		liberalism, plutocracy float64 // societal values, negative = absolutism, aristocracy
		power, crown           string  // EU5 laws
		want, old              []string
	}{
		{"a kingdom", "monarchy", "salic_law", 0, 0, "", "",
			[]string{"law_monarchy", "law_autocracy"}, []string{"law_monarchy", "law_autocracy"}},
		{"a liberal kingdom stays one, but no autocracy", "monarchy", "partition_inheritance", 76, -90, "", "",
			[]string{"law_monarchy", "law_oligarchy"}, []string{"law_parliamentary_republic", "law_oligarchy"}},
		{"a liberal kingdom doesn't vote", "monarchy", "cognatic_primogeniture", 44, 12, "", "",
			[]string{"law_monarchy", "law_oligarchy"}, []string{"law_parliamentary_republic", "law_census_voting"}},
		{"unless it favours the commoners", "monarchy", "partition_inheritance", 33, -58, favorCommoners, "",
			[]string{"law_monarchy", "law_wealth_voting"}, []string{"law_parliamentary_republic", "law_wealth_voting"}},
		{"absolute rule beats a liberal leaning", "monarchy", "salic_law", 40, 0, "", "absolute_rule_policy",
			[]string{"law_monarchy", "law_autocracy"}, []string{"law_parliamentary_republic", "law_census_voting"}},
		{"a plutocratic kingdom doesn't vote", "monarchy", "cognatic_primogeniture", 0, 100, "", "",
			[]string{"law_monarchy", "law_autocracy"}, []string{"law_monarchy", "law_wealth_voting"}},
		{"a liberal theocracy", "theocracy", "papal_election", 50, 90, "", "",
			[]string{"law_theocracy", "law_oligarchy"}, []string{"law_parliamentary_republic", "law_wealth_voting"}},
		{"nobles elect the king", "monarchy", "elective_succession", -50, -100, "", "",
			[]string{"law_monarchy", "law_landed_voting"}, []string{"law_monarchy", "law_autocracy"}},
		{"nobles elect a liberal king", "monarchy", "dynastic_elective_succession", 50, -100, "", "",
			[]string{"law_monarchy", "law_census_voting"}, []string{"law_parliamentary_republic", "law_oligarchy"}},
		{"a kingdom with terms of office", "monarchy", "republic_4_year_terms", -47, 5, "dop_favor_the_ruler", "",
			[]string{"law_monarchy", "law_wealth_voting"}, []string{"law_monarchy", "law_autocracy"}},
		{"an absolutist republic with terms", "republic", "republic_4_year_terms", -86, 0, "", "",
			[]string{"law_presidential_republic", "law_wealth_voting"}, []string{"law_presidential_republic", "law_autocracy"}},
		{"a liberal republic with terms", "republic", "republic_2_year_terms", 100, -50, "", "",
			[]string{"law_parliamentary_republic", "law_census_voting"}, []string{"law_parliamentary_republic", "law_census_voting"}},
		{"a ruler for life from the ruling minority", "republic", "oligarchic_elective", 0, 0, "", "",
			[]string{"law_presidential_republic", "law_oligarchy"}, []string{"law_presidential_republic", "law_oligarchy"}},
		{"values still count in republics", "republic", "oligarchic_elective", 100, 0, "", "",
			[]string{"law_parliamentary_republic", "law_census_voting"}, []string{"law_parliamentary_republic", "law_census_voting"}},
	} {
		ec := &eu5.Country{Government: x.gov, HeirSelection: x.succession,
			Values: map[string]float64{"absolutism_vs_liberalism": x.liberalism, "aristocracy_vs_plutocracy": x.plutocracy},
			Laws:   map[string]string{"distribution_of_power_law": x.power, "crown_rights_laws": x.crown}}
		for mode, want := range map[string][]string{"eu5": x.want, "votes": x.old} {
			c := electionsConverter(mode)
			lm := c.loadLawMap()
			for g := range lm {
				if g != "lawgroup_governance_principles" && g != "lawgroup_distribution_of_power" {
					delete(lm, g)
				}
			}
			cc := &Country{Tag: "AAA", Type: "recognized", Techs: map[string]bool{"democracy": true}, EU5: ec}
			if got := c.lawsByVote(cc, lm, nil); !slices.Equal(got, want) {
				t.Errorf("%s, Elections = %s: %v, want %v", x.name, mode, got, want)
			}
		}
	}
}

// Without the technology Victoria 3 doesn't allow the vote: the country gets
// what it would have had. A liberal leaning also beats censorship.
func TestElectionsWithoutDemocracy(t *testing.T) {
	c := electionsConverter("eu5")
	lm := c.loadLawMap()
	for g := range lm {
		if g != "lawgroup_governance_principles" && g != "lawgroup_distribution_of_power" && g != "lawgroup_free_speech" {
			delete(lm, g)
		}
	}
	for succession, want := range map[string]string{"elective_succession": "law_oligarchy", "salic_law": "law_oligarchy"} {
		ec := &eu5.Country{Government: "monarchy", HeirSelection: succession, Values: map[string]float64{"absolutism_vs_liberalism": 76},
			Laws: map[string]string{"press_law": "censored_press"}}
		cc := &Country{Tag: "AAA", Type: "recognized", Techs: map[string]bool{}, EU5: ec}
		if got := c.lawsByVote(cc, lm, nil); !slices.Equal(got, []string{"law_monarchy", want, "law_right_of_assembly"}) {
			t.Errorf("%s: %v, want a monarchy with %s and right of assembly", succession, got, want)
		}
	}
}

func TestHoldsElections(t *testing.T) {
	c := electionsConverter("eu5")
	lm := c.loadLawMap()
	for succession, want := range map[string]bool{
		"republic_4_year_terms": true, "republic_2_year_terms": true, "elective_succession": true, "dynastic_elective_succession": true,
		"oligarchic_elective": false, "salic_law": false, "bishopric_elective": false, "ritual_selection": false, "": false,
	} {
		if got := c.holdsElections(&eu5.Country{HeirSelection: succession}, lm); got != want {
			t.Errorf("%q: %v, want %v", succession, got, want)
		}
	}
	ec := &eu5.Country{HeirSelection: "republic_4_year_terms"}
	if c.holdsElections(ec, nil) {
		t.Error("elections without law_map.txt")
	}
	c.opt.Elections = "votes"
	if c.holdsElections(ec, lm) {
		t.Error("Elections = votes still looks at EU5's elections")
	}
	c.opt.Elections, c.opt.SocietalValues = "eu5", "off"
	if c.holdsElections(ec, lm) {
		t.Error("SocietalValues = off still looks at EU5's elections")
	}
}
