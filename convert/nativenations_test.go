package convert

import (
	"reflect"
	"strings"
	"testing"
)

func TestNativeNations(t *testing.T) {
	c := historicalWorld(
		// a colony that accepts Native people, and one of another country
		&Country{Tag: "Z03", Name: "New Korea", Capital: "A1", Cultures: []string{"goryeo", "nahua"}},
		&Country{Tag: "Z0B", Name: "Raritan", Capital: "A2", Cultures: []string{"occitan", "lenape"}},
		&Country{Tag: "Z1W", Name: "Cahokia", Capital: "A3", Cultures: []string{"cahokia", "ponca"}},
		&Country{Tag: "Z2B", Name: "Haudenosaunee", Capital: "A4", Cultures: []string{"lenape", "occitan"}},
		&Country{Tag: "Z2C", Name: "Ponca", Capital: "A4", Cultures: []string{"ponca"}}, // a subject
		&Country{Tag: "Z2D", Name: "Tribe", Type: "decentralized", Capital: "A4", Cultures: []string{"ponca"}},
		&Country{Tag: "Z2E", Name: "Tupi", Capital: "B1", Cultures: []string{"tupi", "occitan"}}, // not in North America
		&Country{Tag: "FRA", Name: "France", Capital: "E1", Cultures: []string{"occitan"}},
		&Country{Tag: "Z2F", Name: "Nobody", Capital: "A4", Cultures: []string{"ponca", "occitan"}})
	c.g.CultureHeritage = map[string]string{"goryeo": "heritage_korean", "occitan": "heritage_gallic", "nahua": "heritage_mesoamerican",
		"lenape": "heritage_eastern_woodlands_indian", "cahokia": "heritage_plains_indian", "ponca": "heritage_plains_indian", "tupi": "heritage_amazonian"}
	c.g.HeritageGroup = map[string]string{"heritage_korean": "heritage_group_east_asian", "heritage_gallic": "heritage_group_european",
		"heritage_mesoamerican": nativeAmerican, "heritage_eastern_woodlands_indian": nativeAmerican, "heritage_plains_indian": nativeAmerican, "heritage_amazonian": nativeAmerican}
	for _, st := range []string{"A1", "A2", "A3", "A4"} {
		c.continentOf[st] = "north_america"
	}
	c.continentOf["B1"], c.continentOf["E1"] = "south_america", "europe"
	for i, tag := range []string{"Z03", "Z0B", "Z2B", "Z1W", "Z2C", "Z2D", "Z2E", "FRA"} {
		c.live(c.w.Countries[tag].Capital, tag, c.w.Countries[tag].Cultures[0], "catholic", 9000-i)
	}
	c.w.Pacts = []Pact{{First: "FRA", Second: "Z0B", Type: "colony"}, {First: "FRA", Second: "Z2C", Type: "protectorate"}}
	n, why, unite := c.nativeNations()
	if want := (&NativeNations{Mixed: []string{"Z2B", "Z2E"}}); !unite || !reflect.DeepEqual(n, want) {
		t.Errorf("got %+v (%s), want %+v", n, why, want)
	}
	if want := "the Native nations can unite it: Haudenosaunee (Z2B), Cahokia (Z1W); not for countries with another main culture that accept a Native one: New Korea (Z03), Raritan (Z0B)"; why != want {
		t.Errorf("got %q\nwant %q", why, want)
	}

	// only colonies: nobody can unite it, but the limit stays for them
	delete(c.w.Countries, "Z1W")
	delete(c.w.Countries, "Z2B")
	if n, why, unite = c.nativeNations(); n == nil || unite || !strings.HasPrefix(why, "no independent Native nation in North America; not for") {
		t.Errorf("%+v, %v (%s)", n, unite, why)
	}
}
