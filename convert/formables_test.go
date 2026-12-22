package convert

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func formablesGame(t *testing.T) *v3.Game {
	dir := t.TempDir()
	p := filepath.Join(dir, "common", "country_formation")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	text := `GBR = { use_culture_states = yes required_states_fraction = 0.75 ai_will_do = { always = yes } }
MAL = { states = { S1 S2 } ai_will_do = { always = yes } }
CZH = { STATES = { S1 S2 S3 S4 } }
GER = { geographic_region = geographic_region_germany is_major_formation = yes }`
	if err := os.WriteFile(filepath.Join(p, "00.txt"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	g := &v3.Game{Dir: dir, States: map[string]*v3.State{},
		VanillaHomes: map[string][]string{"H1": {"british"}, "H2": {"british", "irish"}, "H3": {"scottish"}, "H4": {"irish"}},
		Regions:      map[string]map[string]bool{"geographic_region_germany": {"S1": true, "S9": true}},
		Countries: map[string]*v3.CountryDef{"GBR": {Tag: "GBR", Cultures: []string{"british", "scottish"}}, "MAL": {Tag: "MAL", Cultures: []string{"mande"}},
			"CZH": {Tag: "CZH", Cultures: []string{"czech"}}, "GER": {Tag: "GER", Cultures: []string{"north_german"}}}}
	for _, st := range []string{"S1", "S2", "S3", "S4", "H1", "H2", "H3", "H4"} {
		g.States[st] = &v3.State{Name: st}
	}
	return g
}

func TestFormationFiles(t *testing.T) {
	files, by := formablesGame(t).FormationFiles()
	if len(files) != 1 || len(by["00.txt"]) != 4 {
		t.Fatalf("files %v, %d formations", files, len(by["00.txt"]))
	}
	gbr, mal, czh, ger := by["00.txt"][0], by["00.txt"][1], by["00.txt"][2], by["00.txt"][3]
	if !gbr.ByCulture || !reflect.DeepEqual(gbr.States, []string{"H1", "H2", "H3"}) || gbr.Fraction != 0.75 {
		t.Errorf("GBR %+v", gbr)
	}
	if mal.ByCulture || !reflect.DeepEqual(mal.States, []string{"S1", "S2"}) || mal.Fraction != 0.75 {
		t.Errorf("MAL %+v", mal)
	}
	if len(czh.States) != 4 {
		t.Errorf("CZH writes its states in capitals: %v", czh.States)
	}
	if !ger.Major || !reflect.DeepEqual(ger.States, []string{"S1"}) {
		t.Errorf("GER %+v (S9 is no state)", ger)
	}
}

func TestFormables(t *testing.T) {
	land := func(tags ...string) map[string]*RegionState {
		m := map[string]*RegionState{}
		for _, tag := range tags {
			m[tag] = &RegionState{}
		}
		return m
	}
	w := &World{Countries: map[string]*Country{
		"ENG": {Tag: "ENG", Cultures: []string{"eu5_anglo_saxon"}},
		"AFR": {Tag: "AFR", Cultures: []string{"dutch", "eu5_soninke"}},
		"GAO": {Tag: "GAO", Cultures: []string{"eu5_soninke"}},
		"BOH": {Tag: "BOH", Cultures: []string{"eu5_slovien"}},
		"OLD": {Tag: "OLD", Cultures: []string{"eu5_mercian"}}, // no land
	}, Regions: map[string]map[string]*RegionState{
		"H1": land("ENG"), "H2": land("ENG"), "H3": land("ENG", "GAO"), "S1": land("AFR"), "S2": land("AFR", "GAO"), "S3": land("BOH"),
	}, NewCultures: []*NewCulture{{Key: "eu5_anglo_saxon", Base: "british"}, {Key: "eu5_mercian", Base: "british"}, {Key: "eu5_kentish", Base: "british"},
		{Key: "eu5_soninke", Base: "mande"}, {Key: "eu5_slovien", Base: "czech"}}}
	w.Regions["H1"]["ENG"].Pops = []PopOut{{Culture: "eu5_mercian", Size: kinPeople}, {Culture: "eu5_kentish", Size: kinPeople - 1}}
	c := &converter{g: formablesGame(t), w: w, opt: Options{FormableCountries: "eu5"}, logf: func(string, ...any) {}}
	c.formables()
	f := w.Formables
	if f == nil {
		t.Fatal("no formables")
	}
	// a culture counts with a country of its own or enough people
	if want := []string{"british", "scottish", "eu5_anglo_saxon", "eu5_mercian"}; !reflect.DeepEqual(f.Cultures([]string{"british", "scottish"}), want) {
		t.Errorf("cultures of Great Britain %v, want %v", f.Cultures([]string{"british", "scottish"}), want)
	}
	// countries with the land at the start: England holds Britain, Africa all
	// of Mali; Gao has one of two states, Bohemia one of four
	if want := map[string][]string{"GBR": {"ENG"}, "MAL": {"AFR"}}; !reflect.DeepEqual(f.Holders, want) {
		t.Errorf("holders %v, want %v", f.Holders, want)
	}
	// vanilla: nothing changes
	w.Formables, c.opt.FormableCountries = nil, "vanilla"
	if c.formables(); w.Formables != nil {
		t.Error("FormableCountries = vanilla changed the nations")
	}
}

func TestCK3Culture(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ck3_cultures.txt"), []byte("# notes\nanglo_saxon = british\ngothic = no_such_culture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g := &v3.Game{CultureNodes: map[string]*pdx.Node{}, CultureHeritage: map[string]string{"south_italian": "italic", "north_italian": "italic", "french": "gallic", "dutch": "netherlandish"}}
	for _, k := range []string{"british", "turkish", "persian", "south_italian", "north_italian", "french", "dutch"} {
		g.CultureNodes[k] = &pdx.Node{}
	}
	names := map[int]string{1: "anglo_saxon", 2: "t_rkish", 3: "cisalpine", 4: "saxon", 5: "gothic", 6: "alpine"}
	defs := &eu5.Defs{Cultures: map[string]*eu5.CultureDef{}}
	for _, n := range names {
		defs.Cultures[n] = &eu5.CultureDef{Name: n, FromCK3: n != "saxon"}
	}
	c := &converter{g: g, w: &World{Names: map[string]string{"t_rkish": "Türkish"}}, s: &eu5.Save{Cultures: map[int]*eu5.Culture{}}, opt: Options{DataDir: dir, Defs: defs},
		// a third of the Cisalpines live among North Italians, a few among
		// South Italians and more among the French, who have another heritage
		geoScore:      map[int]map[string]float64{3: {"north_italian": 40, "south_italian": 5, "french": 60}, 6: {"north_italian": 9, "south_italian": 5}},
		cultRelPeople: map[int]map[int]float64{3: {1: 120}, 6: {1: 120}}}
	for id, n := range names {
		c.s.Cultures[id] = &eu5.Culture{Name: n}
	}
	for _, x := range []struct {
		id          int
		found, want string
	}{
		{1, "dutch", "british"},               // the list
		{2, "persian", "turkish"},             // same display name without accents
		{3, "south_italian", "north_italian"}, // same heritage, where they live
		{4, "dutch", "dutch"},                 // not from CK3
		{5, "dutch", "dutch"},                 // the list names an unknown culture
		{6, "south_italian", "south_italian"}, // not clearly more among the others
	} {
		if got, _ := c.ck3Culture(x.id, x.found, ""); got != x.want {
			t.Errorf("%s: %s, want %s", names[x.id], got, x.want)
		}
	}
	c.opt.CK3Cultures = "language"
	if got, _ := c.ck3Culture(1, "dutch", ""); got != "dutch" {
		t.Errorf("CK3Cultures = language: %s", got)
	}
}
