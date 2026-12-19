package convert

import (
	"reflect"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func TestMoreHomelands(t *testing.T) {
	malaria := pdx.ParseString(`STATE_A = { traits = { "state_trait_malaria" } }`)[0]
	dry := pdx.ParseString(`STATE_C = { traits = { "state_trait_natural_harbors" } }`)[0]
	c := &converter{
		g: &v3.Game{
			States:       map[string]*v3.State{"STATE_A": {Node: malaria}, "STATE_C": {Node: dry}},
			VanillaHomes: map[string][]string{"STATE_A": {"soninke"}},
		},
		s: &eu5.Save{},
		w: &World{
			NewCultures: []*NewCulture{{Key: "eu5_soninke", Base: "soninke"}},
			Countries:   map[string]*Country{"Z00": {Tag: "Z00", Cultures: []string{"dutch"}, Capital: "STATE_B"}},
			Regions:     map[string]map[string]*RegionState{"STATE_A": {"Z00": {}}, "STATE_C": {"Z00": {}}},
		},
		continentOf: map[string]string{"STATE_A": "africa", "STATE_B": "africa", "STATE_C": "africa"},
		opt:         Options{Homelands: "eu5"},
		logf:        func(string, ...any) {},
	}
	people := map[string]float64{"eu5_soninke": 1, "dutch": 3, "polish": 1, "wolof": 12, "akan": 83}
	homes := map[string]bool{"akan": true}
	c.moreHomelands("STATE_A", homes, people, 100)
	want := map[string]bool{"akan": true, "eu5_soninke": true, "dutch": true, "wolof": true}
	if !reflect.DeepEqual(homes, want) {
		t.Errorf("malaria state homelands %v, want %v", homes, want)
	}
	// no malaria: the owner's main culture is no reason
	homes = map[string]bool{"akan": true}
	c.moreHomelands("STATE_C", homes, people, 100)
	if homes["dutch"] || !homes["wolof"] {
		t.Errorf("state without malaria homelands %v", homes)
	}
	// Homelands = share (V1.24) adds nothing
	c.opt.Homelands = "share"
	homes = map[string]bool{"akan": true}
	c.moreHomelands("STATE_A", homes, people, 100)
	if len(homes) != 1 {
		t.Errorf("Homelands = share added %v", homes)
	}
}
