package convert

import (
	"math"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func bureaucracyWorld() *converter {
	return &converter{
		logf: func(string, ...any) {},
		tech: &v3.TechData{
			BuildingPMGs: map[string][]string{
				"building_government_administration": {"pmg_admin"},
				paperMill:                            {"pmg_pulp", "pmg_automation"},
			},
			PMGs: map[string][]string{
				"pmg_admin":      {"pm_simple", "pm_drawers", "pm_filing"},
				"pmg_pulp":       {"pm_pulp", "pm_sulfite"},
				"pmg_automation": {"pm_none"},
			},
			PMReq:         map[string][]string{"pm_drawers": {"centralization"}, "pm_filing": {"central_archives"}},
			PMTaxCapacity: map[string]float64{"pm_simple": 2, "pm_drawers": 10, "pm_filing": 15},
			PMBureaucracy: map[string]float64{"pm_simple": 10, "pm_drawers": 50, "pm_filing": 65},
			PMPaperIn:     map[string]float64{"pm_drawers": 10, "pm_filing": 20},
			PMPaperOut:    map[string]float64{"pm_pulp": 40, "pm_sulfite": 70},
			BuildingReq:   map[string][]string{paperMill: {"manufacturies"}},
			Techs:         map[string]bool{"centralization": true, "tech_bureaucracy": true, "central_archives": true, "manufacturies": true},
			TechReq:       map[string][]string{"centralization": {"tech_bureaucracy"}},
			Laws: map[string]*v3.LawDef{
				"law_traditionalism": {BureaucracyPop: -0.25},
				"law_cheap_schools":  {BureaucracyInst: -0.5},
			},
			InstitutionMax: map[string]map[string]int{
				"rationalism":        {"institution_schools": 1},
				"empiricism":         {"institution_schools": 1},
				"law_children_study": {"institution_schools": 2},
			},
		},
		w: &World{
			Countries: map[string]*Country{
				"EMP": {Tag: "EMP", EU5: &eu5.Country{Government: "monarchy"}, Techs: map[string]bool{}, Laws: []string{"law_traditionalism"}, Institutions: map[string]int{"institution_schools": 1}},
				"TRI": {Tag: "TRI", EU5: &eu5.Country{Government: "tribe"}, Techs: map[string]bool{}},
			},
			Regions: map[string]map[string]*RegionState{
				"STATE_A": {"EMP": {State: "STATE_A", Total: 30000000}},
				"STATE_B": {"EMP": {State: "STATE_B", Total: 10000000}, "TRI": {State: "STATE_B", Total: 50000}},
				"STATE_C": {"EMP": {State: "STATE_C", Total: 5000000, Unincorporated: true}},
			},
		},
	}
}

func TestBureaucracyUse(t *testing.T) {
	c := bureaucracyWorld()
	emp := c.w.Countries["EMP"]
	// two incorporated states, 40M people at 40 per million less 25%, one level of schools
	if got, want := math.Round(c.bureaucracyUse(emp)), 20+40*40*0.75+400.0; got != want {
		t.Errorf("the empire uses %v bureaucracy, want %v", got, want)
	}
	emp.Laws = append(emp.Laws, "law_cheap_schools")
	if got, want := math.Round(c.bureaucracyUse(emp)), 20+40*40*0.75+200.0; got != want {
		t.Errorf("with cheaper institutions it uses %v, want %v", got, want)
	}
	// an institution level costs at least 10
	tri := c.w.Countries["TRI"]
	tri.Institutions = map[string]int{"institution_schools": 2}
	if got, want := math.Round(c.bureaucracyUse(tri)), 10+0.05*40+20; got != want {
		t.Errorf("the tribe uses %v bureaucracy, want %v", got, want)
	}
}

func TestCentralizeAndAdministrationsNeeded(t *testing.T) {
	c := bureaucracyWorld()
	emp, tri := c.w.Countries["EMP"], c.w.Countries["TRI"]
	use := c.bureaucracyUse(emp) // 1620
	techs := c.centralize(emp, c.techsOf(emp), 20, use)
	if !techs["centralization"] || !techs["tech_bureaucracy"] || !c.techsOf(emp)["centralization"] {
		t.Fatalf("an empire short of bureaucracy gets no centralization technology: %v", techs)
	}
	// 1620 x 1.05 less the 100 every country has, at 50 a level
	if n := c.adminsNeeded(techs, use, 45e6); n != 33 {
		t.Errorf("the empire needs %d administrations, want 33", n)
	}
	if n := c.adminsNeeded(techs, use, smallCountry-1); n != 0 {
		t.Errorf("a small country gets %d administrations for its bureaucracy, want 0", n)
	}
	if c.centralize(tri, c.techsOf(tri), 0, 1000)["centralization"] {
		t.Error("a tribe gets the centralization technology")
	}
	rich := &Country{Tag: "RIC", EU5: &eu5.Country{Government: "monarchy"}, Techs: map[string]bool{}}
	if c.centralize(rich, c.techsOf(rich), 100, 500)["centralization"] {
		t.Error("a country with enough bureaucracy gets the centralization technology")
	}
	if c.burStats.techs != 1 {
		t.Errorf("%d technologies counted, want 1", c.burStats.techs)
	}
}

func TestSpread(t *testing.T) {
	got := spread(10, map[string]float64{"a": 5, "b": 3, "c": 1.4, "d": 0.6})
	if got["a"] != 5 || got["b"] != 3 || got["c"] != 1 || got["d"] != 1 {
		t.Errorf("10 over 5, 3, 1.4 and 0.6: %v", got)
	}
	if n := sumLevels(spread(3, map[string]float64{"a": 1, "b": 0})); n != 3 {
		t.Errorf("spread gives %d of 3", n)
	}
	if n := sumLevels(spread(-2, map[string]float64{"a": 1})); n != 0 {
		t.Errorf("a negative number spreads to %d", n)
	}
}

func TestSupplyPaper(t *testing.T) {
	admin := map[string]map[string]int{"STATE_A": {"EMP": 30}, "STATE_B": {"EMP": 10}}
	c := bureaucracyWorld()
	emp := c.w.Countries["EMP"]
	emp.Techs = map[string]bool{"centralization": true, "manufacturies": true}
	// 40 administrations use 400 paper, 10 mills; it has 4 in state B
	gen := econ{"STATE_B": {"EMP": {paperMill: 4}}}
	c.supplyPaper(gen, admin)
	if n := gen["STATE_B"]["EMP"][paperMill]; n != 10 || len(gen["STATE_A"]) != 0 {
		t.Errorf("mills where it makes paper: %v, want 10 in STATE_B", gen)
	}
	// a second time nothing is missing
	c.supplyPaper(gen, admin)
	if n := gen["STATE_B"]["EMP"][paperMill]; n != 10 || c.burStats.mills != 6 {
		t.Errorf("mills are added to a country that has enough: %v", gen)
	}
	// without mills they follow the people
	gen = econ{}
	c.supplyPaper(gen, admin)
	if gen["STATE_A"]["EMP"][paperMill] <= gen["STATE_B"]["EMP"][paperMill] {
		t.Errorf("new mills don't follow the people: %v", gen)
	}
	// no technology for mills, no mills; nor with Economy = vanilla
	emp.Techs = map[string]bool{"centralization": true}
	gen = econ{}
	c.supplyPaper(gen, admin)
	c.supplyPaper(nil, admin)
	if len(gen) != 0 {
		t.Errorf("mills without the technology: %v", gen)
	}
}

func TestAllowedInstitution(t *testing.T) {
	c := bureaucracyWorld()
	techs := map[string]bool{"rationalism": true, "empiricism": true}
	for _, x := range []struct {
		lv    int
		techs map[string]bool
		laws  []string
		want  int
	}{
		{3, techs, nil, 2},
		{3, techs, []string{"law_children_study"}, 3},
		{1, techs, nil, 1},
		{3, nil, nil, 1},
	} {
		if got := c.allowedInstitution("institution_schools", x.lv, x.techs, x.laws); got != x.want {
			t.Errorf("schools at level %d with %v %v: %d, want %d", x.lv, x.techs, x.laws, got, x.want)
		}
	}
}
