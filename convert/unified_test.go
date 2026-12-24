package convert

import (
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

// Culture groups unified in EU5: the save gives the new culture the definition
// of the culture that unified the group.
func TestUnifiedCultures(t *testing.T) {
	setup := func(cultures string, names map[string]string) *converter {
		c := &converter{
			g: &v3.Game{Cultures: map[string]string{"han": "confucian", "muisca": "animist"}, CultureHeritage: map[string]string{"han": "heritage_han"},
				CultureNodes: map[string]*pdx.Node{"han": {}, "muisca": {}}},
			w: &World{Names: names, CultureMap: map[int]string{}, CultureNames: map[string]string{}, ReligionMap: map[int]string{1: "mahayana", 2: "eu5_quranist"}},
			s: &eu5.Save{Cultures: map[int]*eu5.Culture{
				1: {ID: 1, Name: "wu_culture", Color: [3]int{1, 1, 1}},
				2: {ID: 2, Name: "wu_culture", Color: [3]int{2, 2, 2}, Group: "chinese_group"},
				3: {ID: 3, Name: "han"},
				4: {ID: 4, Name: "han", Color: [3]int{4, 4, 4}, Group: "sinitic_group"},
				5: {ID: 5, Name: "calima_culture"},
				6: {ID: 6, Name: "calima_culture", Group: "calima_group"},
			}},
			opt:           Options{Cultures: cultures, Defs: &eu5.Defs{Cultures: map[string]*eu5.CultureDef{"wu_culture": {Name: "wu_culture", Language: "chinese"}}}},
			cultRules:     []*cultureRule{{v3: "han", languages: set([]string{"chinese"})}},
			cultCache:     map[cultKey]string{},
			cultureHow:    map[int]string{},
			cultureBase:   map[int]string{},
			newCulture:    map[string]*NewCulture{},
			geoCulture:    map[int]string{5: "muisca", 6: "muisca"},
			cultRelPeople: map[int]map[int]float64{1: {1: 100, 2: 5}, 2: {1: 10, 2: 200}},
		}
		for id := range c.s.Cultures {
			c.culture(id)
		}
		return c
	}
	check := func(what string, c *converter, want map[int]string) {
		t.Helper()
		for id, w := range want {
			if got := c.cultureAt(id, 1, "STATE_ZHEJIANG", "CHI"); got != w {
				t.Errorf("%s: culture %d is %s, want %s", what, id, got, w)
			}
		}
	}
	names := map[string]string{"wu_culture": "Wu", "chinese_group": "Chinese", "han": "Han", "sinitic_group": "Sinitic", "calima_culture": "Calima", "calima_group": "Calima"}

	c := setup("eu5", names)
	check("one to one", c, map[int]string{
		1: "eu5_wu_culture", 2: "eu5_chinese_group",
		3: "han", 4: "eu5_sinitic_group", // also when Victoria 3 has the culture that unified the group
		5: "eu5_calima_culture", 6: "eu5_calima_culture", // both called Calima: one culture
	})
	// its own name, colour and religion, with the traits and the goods demand
	// of the culture that unified it
	for key, want := range map[string]NewCulture{
		"eu5_wu_culture":    {Key: "eu5_wu_culture", Name: "Wu", Base: "han", Religion: "mahayana", Color: [3]int{1, 1, 1}, EU5: "wu_culture"},
		"eu5_chinese_group": {Key: "eu5_chinese_group", Name: "Chinese", Base: "han", Religion: "eu5_quranist", Color: [3]int{2, 2, 2}, EU5: "wu_culture"},
		"eu5_sinitic_group": {Key: "eu5_sinitic_group", Name: "Sinitic", Base: "han", Religion: "confucian", Color: [3]int{4, 4, 4}, EU5: "han"},
	} {
		n := c.newCulture[key]
		if n == nil {
			t.Errorf("no culture %s", key)
			continue
		}
		if n.Key != want.Key || n.Name != want.Name || n.Base != want.Base || n.Religion != want.Religion || n.Color != want.Color || n.EU5 != want.EU5 {
			t.Errorf("%s: %+v, want %+v", key, *n, want)
		}
	}
	if c.cultureHow[3] != "same name" || c.cultureHow[4] != "own culture, traits of han" {
		t.Errorf("found by %q and %q", c.cultureHow[3], c.cultureHow[4])
	}

	// without EU5's texts nothing says that two names are the same
	c = setup("eu5", map[string]string{})
	check("no texts", c, map[int]string{1: "eu5_wu_culture", 2: "eu5_chinese_group", 5: "eu5_calima_culture", 6: "eu5_calima_group"})
	if n := c.newCulture["eu5_chinese_group"]; n != nil && n.Name != "Chinese" {
		t.Errorf("without texts it is called %q", n.Name)
	}

	// Victoria 3 cultures only: as the culture that unified it
	check("vanilla cultures", setup("vanilla", names), map[int]string{1: "han", 2: "han", 3: "han", 4: "han", 5: "muisca", 6: "muisca"})
}
