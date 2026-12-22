package convert

import (
	"slices"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func lawTestTech() *v3.TechData {
	laws := map[string]*v3.LawDef{}
	for g, ls := range map[string][]string{
		"lawgroup_slavery":             {"law_slavery_banned", "law_legacy_slavery", "law_debt_slavery", "law_slave_trade", "law_colonial_slavery"},
		"lawgroup_labour_associations": {"law_guild_system", "law_combination_acts"},
		"lawgroup_bureaucracy":         {"law_hereditary_bureaucrats", "law_crownland_diets", "law_appointed_bureaucrats", "law_elected_bureaucrats"},
		"lawgroup_economic_system":     {"law_laissez_faire"},
	} {
		for _, l := range ls {
			laws[l] = &v3.LawDef{Group: g}
		}
	}
	laws["law_guild_system"].Disallowing = []string{"law_laissez_faire"}
	return &v3.TechData{Laws: laws}
}

func TestSlaveryLaw(t *testing.T) {
	for _, x := range []struct {
		name, mode, gov, ctype string
		people, slaves         float64
		outlawed               bool
		want                   string
	}{
		{"no slaves", "slaves", "monarchy", "", 1000, 0, false, "law_slavery_banned"},
		{"no slaves, tribe", "slaves", "tribe", "", 1000, 0, false, "law_slavery_banned"},
		{"no slaves, old rule", "legacy", "monarchy", "", 1000, 0, false, "law_legacy_slavery"},
		{"no slaves, tribe, old rule", "legacy", "tribe", "", 1000, 0, false, "law_debt_slavery"},
		{"a few slaves", "slaves", "monarchy", "", 1000, 1, false, "law_legacy_slavery"},
		{"a few slaves, horde", "slaves", "steppe_horde", "", 1000, 1, false, "law_debt_slavery"},
		{"many slaves", "slaves", "monarchy", "", 1000, 50, false, "law_slave_trade"},
		{"many slaves, colonial nation", "slaves", "monarchy", "colonial", 1000, 50, false, "law_colonial_slavery"},
		{"many slaves, outlawed", "slaves", "monarchy", "", 1000, 50, true, "law_slavery_banned"},
		{"people unknown", "slaves", "monarchy", "", 0, 0, false, "law_legacy_slavery"},
	} {
		c := &converter{opt: Options{SocietalValues: "weighted", SlaveryLaw: x.mode}, tech: lawTestTech(),
			lawFacts: map[int64]*lawFact{7: {people: x.people, slaves: x.slaves}}}
		cc := &Country{Tag: "AAA", Type: x.ctype, EU5: &eu5.Country{ID: 7, Government: x.gov}}
		el := map[string]bool{"slavery_outlawed": x.outlawed}
		if got := c.weightedLaw(cc, &lawGroupRules{group: "lawgroup_slavery"}, el, "law_legacy_slavery", map[string]bool{}, nil); got != x.want {
			t.Errorf("%s: %s, want %s", x.name, got, x.want)
		}
	}
}

func TestWorkerLaws(t *testing.T) {
	act := []string{"licensing_of_the_press_act", "the_combination_act"}
	for _, x := range []struct {
		name, mode, pick string
		reforms          []string
		econ             string
		law, privilege   string
		want             string
	}{
		{"unions outlawed", "eu5", "law_guild_system", act, "", "", "", "law_combination_acts"},
		{"not outlawed", "eu5", "law_combination_acts", nil, "law_traditionalism", "", "", "law_guild_system"},
		{"laissez-faire rules guilds out", "eu5", "law_combination_acts", nil, "law_laissez_faire", "", "", "law_combination_acts"},
		{"interventionism", "eu5", "law_guild_system", nil, "law_interventionism", "curtail_burghers_policy", "", "law_combination_acts"},
		{"interventionism, strong guilds", "eu5", "law_guild_system", nil, "law_interventionism", "strong_guilds_policy", "", "law_guild_system"},
		{"interventionism, formal guilds", "eu5", "law_guild_system", nil, "law_interventionism", "", "formal_guilds", "law_guild_system"},
		{"strong guilds but unions outlawed", "eu5", "law_guild_system", act, "law_interventionism", "strong_guilds_policy", "", "law_combination_acts"},
		{"interventionism, unions rule only", "unions", "law_guild_system", nil, "law_interventionism", "", "", "law_guild_system"},
		{"old votes", "votes", "law_combination_acts", nil, "", "", "", ""},
		{"old votes, unions outlawed", "votes", "law_guild_system", act, "", "", "", ""},
	} {
		c := &converter{opt: Options{SocietalValues: "weighted", WorkerLaws: x.mode}, tech: lawTestTech(), lawFacts: map[int64]*lawFact{}}
		cc := &Country{Tag: "AAA", EU5: &eu5.Country{Reforms: x.reforms, Laws: map[string]string{"burghers_rights_laws": x.law}, Privileges: []string{x.privilege}}}
		have := map[string]bool{x.econ: true}
		if got := c.weightedLaw(cc, &lawGroupRules{group: "lawgroup_labour_associations"}, nil, x.pick, have, nil); got != x.want {
			t.Errorf("%s: %q, want %q", x.name, got, x.want)
		}
	}
}

func TestBureaucratLaws(t *testing.T) {
	const exam = "continue_the_imperial_examination"
	for _, x := range []struct {
		name, gov, cabinet, exam string
		votes, austria           bool
		want                     []string
	}{
		{"meritocratic monarchy", "monarchy", "meritocratic_recruitment_policy", "", false, false, []string{"law_appointed_bureaucrats"}},
		{"meritocratic republic without a vote", "republic", "meritocratic_recruitment_policy", "", false, false, []string{"law_appointed_bureaucrats"}},
		{"meritocratic republic with a vote", "republic", "meritocratic_recruitment_policy", "", true, false, []string{"law_elected_bureaucrats", "law_appointed_bureaucrats"}},
		{"a monarchy with a vote still appoints", "monarchy", "meritocratic_recruitment_policy", "", true, false, []string{"law_appointed_bureaucrats"}},
		{"sinicized cabinet", "monarchy", "sinicized_cabinet_policy", "", false, false, []string{"law_appointed_bureaucrats"}},
		{"examinations before the dynasty", "monarchy", "dynastic_administration_policy", exam, false, false, []string{"law_appointed_bureaucrats"}},
		{"dynasty", "monarchy", "dynastic_administration_policy", "", false, false, []string{"law_hereditary_bureaucrats"}},
		{"dynasty in Austria", "monarchy", "dynastic_administration_policy", "", false, true, []string{"law_crownland_diets", "law_hereditary_bureaucrats"}},
		{"nobles of the robe, examinations abolished", "monarchy", "nobles_of_the_robe_policy", "abolish_imperial_examination", false, false, []string{"law_hereditary_bureaucrats"}},
		{"clergy: left to votes and nobles", "monarchy", "administrative_clergy_policy", "", false, false, nil},
		{"no cabinet law", "monarchy", "", "", false, false, nil},
	} {
		ec := &eu5.Country{Government: x.gov, Laws: map[string]string{"cabinet_laws": x.cabinet, "imperial_examination_law": x.exam}}
		if got := bureaucratLaws(ec, x.votes, x.austria); !slices.Equal(got, x.want) {
			t.Errorf("%s: %v, want %v", x.name, got, x.want)
		}
	}
	// the old way: a strong nobility no longer matters here, only the votes
	c := &converter{opt: Options{SocietalValues: "weighted", Bureaucrats: "votes"}, tech: lawTestTech(), lawFacts: map[int64]*lawFact{}}
	cc := &Country{Tag: "AAA", EU5: &eu5.Country{Government: "monarchy", Laws: map[string]string{"cabinet_laws": "meritocratic_recruitment_policy"}}}
	gr := &lawGroupRules{group: "lawgroup_bureaucracy"}
	if got := c.weightedLaw(cc, gr, nil, "law_hereditary_bureaucrats", map[string]bool{}, nil); got != "" {
		t.Errorf("Bureaucrats = votes changed the law to %s", got)
	}
	c.opt.Bureaucrats = "eu5"
	if got := c.weightedLaw(cc, gr, nil, "law_hereditary_bureaucrats", map[string]bool{}, nil); got != "law_appointed_bureaucrats" {
		t.Errorf("Bureaucrats = eu5 gives %q, want appointed", got)
	}
}
