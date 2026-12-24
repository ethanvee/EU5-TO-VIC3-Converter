package convert

import (
	"reflect"
	"strings"
	"testing"

	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

// americas is a small North America. The states lie next to each other from west
// to east, the capitals of colonial powers in Europe.
func americas(countries ...*Country) *converter {
	c := historicalWorld(countries...)
	c.g.CultureHeritage = map[string]string{"goryeo": "heritage_korean", "yankee": "heritage_british", "lenape": "heritage_eastern_woodlands_indian"}
	c.g.HeritageGroup = map[string]string{"heritage_eastern_woodlands_indian": nativeAmerican}
	c.g.StrategicOf, c.g.Seas = map[string]string{}, map[string]string{"1": "STATE_PACIFIC_SEABOARD", "2": "STATE_GULF_OF_MEXICO", "3": "STATE_HUDSON_BAY", "4": "STATE_MID_ATLANTIC_COAST"}
	c.g.ProvinceState, c.adj = map[string]string{}, map[string][]string{}
	for region, states := range map[string]string{
		"region_pacific_coast":  "CALIFORNIA 1, OREGON 1, WASHINGTON 1, IDAHO, NEVADA, UTAH, ARIZONA, BRITISH_COLUMBIA 1",
		"region_great_plains":   "MONTANA, WYOMING, COLORADO, NORTH_DAKOTA, SOUTH_DAKOTA, NEBRASKA, KANSAS, OKLAHOMA, NEW_MEXICO, TEXAS 2, LOUISIANA 2, ARKANSAS, MISSOURI, IOWA, MINNESOTA",
		"region_atlantic_coast": "ILLINOIS, OHIO, NEW_YORK 4",
		"region_canada":         "MANITOBA 3, SASKATCHEWAN, ALBERTA, ONTARIO 3",
		"region_mexico":         "SONORA 1",
	} {
		for _, s := range strings.Split(states, ", ") {
			f := strings.Fields(s)
			st, sea := "STATE_"+f[0], ""
			if len(f) > 1 {
				sea = "naval_exit_id = " + f[1]
			}
			c.g.States[st] = &v3.State{Name: st, Node: pdx.Parse([]byte(st + " = { " + sea + " }"))[0]}
			c.g.StrategicOf[st], c.g.ProvinceState[st], c.continentOf[st] = region, st, "north_america"
		}
	}
	c.continentOf["STATE_PARIS"] = "europe"
	for _, line := range []string{
		"CALIFORNIA NEVADA UTAH WYOMING NEBRASKA IOWA ILLINOIS OHIO NEW_YORK",
		"CALIFORNIA ARIZONA NEW_MEXICO TEXAS LOUISIANA",
		"NEW_MEXICO OKLAHOMA ARKANSAS LOUISIANA",
		"OKLAHOMA TEXAS",
		"OKLAHOMA KANSAS COLORADO UTAH",
		"CALIFORNIA OREGON WASHINGTON BRITISH_COLUMBIA ALBERTA SASKATCHEWAN MANITOBA ONTARIO NEW_YORK",
		"ARIZONA SONORA TEXAS",
	} {
		l := strings.Fields(line)
		for i := 1; i < len(l); i++ {
			a, b := "STATE_"+l[i-1], "STATE_"+l[i]
			c.adj[a] = append(c.adj[a], b)
		}
	}
	return c
}

// settle gives a country people and provinces in states: "CALIFORNIA 5000 3" is
// 5,000 people on three provinces.
func (c *converter) settle(tag, culture string, states ...string) {
	for _, s := range states {
		f := strings.Fields(s)
		n := 0
		for _, d := range f[1] {
			n = 10*n + int(d-'0')
		}
		c.live("STATE_"+f[0], tag, culture, "catholic", n)
		c.w.Regions["STATE_"+f[0]][tag].Provinces = strings.Split(strings.Repeat("p", len(f[2])), "")
	}
}

func TestDestinyFromTheWest(t *testing.T) {
	c := americas(
		&Country{Tag: "Z03", Name: "New Korea", Capital: "STATE_CALIFORNIA", Cultures: []string{"goryeo", "lenape"}},
		&Country{Tag: "Z1W", Name: "Cahokia", Capital: "STATE_MISSOURI", Cultures: []string{"lenape"}}, // bigger, but a Native nation
		&Country{Tag: "Z0B", Name: "Raritan", Capital: "STATE_NEW_YORK", Cultures: []string{"yankee"}}, // bigger, but a colony
		&Country{Tag: "Z2H", Name: "Bulbancha", Capital: "STATE_LOUISIANA", Cultures: []string{"lenape"}},
		&Country{Tag: "Z99", Name: "Puppet", Capital: "STATE_KANSAS", Cultures: []string{"lenape"}},
		&Country{Tag: "FRA", Name: "France", Capital: "STATE_PARIS", Cultures: []string{"yankee"}},
		&Country{Tag: "Z0I", Name: "Italy", Capital: "STATE_PARIS", Cultures: []string{"yankee"}})
	c.settle("Z03", "goryeo", "CALIFORNIA 900000 xxx", "OREGON 90000 xx", "WASHINGTON 90000 xx", "IDAHO 1000 x", "NEVADA 1000 x", "ARIZONA 1000 x", "NEW_MEXICO 1000 x", "TEXAS 5000 xxx", "MONTANA 1000 x", "KANSAS 1000 x", "UTAH 1000 xx")
	c.settle("Z1W", "lenape", "MISSOURI 5000000 x", "UTAH 10 x")
	c.settle("Z0B", "yankee", "NEW_YORK 7000000 x", "IOWA 300000 x", "MINNESOTA 100000 x")
	c.settle("Z2H", "lenape", "LOUISIANA 400000 x", "ARKANSAS 90000 x", "TEXAS 1000 x", "OKLAHOMA 1000 x")
	c.settle("Z0I", "yankee", "NEBRASKA 1000 x")
	c.settle("Z99", "lenape", "KANSAS 1000 x")
	c.w.Pacts = []Pact{{First: "FRA", Second: "Z0B", Type: "colony"}, {First: "Z0I", Second: "Z2H", Type: "colony"}, {First: "Z03", Second: "Z99", Type: "puppet"}}
	d, why := c.destiny()
	st := func(names string) []string {
		var l []string
		for _, n := range strings.Fields(names) {
			l = append(l, "STATE_"+n)
		}
		return l
	}
	want := &Destiny{Country: "Z03", People: "goryeo", From: "west",
		Frontier: st("UTAH NEBRASKA OKLAHOMA"), // Kansas is its puppet's
		Beyond:   st("MINNESOTA IOWA MISSOURI ARKANSAS LOUISIANA TEXAS"),
		Regions:  []string{"region_great_plains", "region_pacific_coast"}, Focus: "region_great_plains", ForSale: louisiana,
		Route: st("CALIFORNIA ARIZONA NEW_MEXICO TEXAS")}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("(%s)\n got %+v\nwant %+v", why, d, want)
	}
	if want := "New Korea (Z03) takes the place of the United States, with 1.1M people the biggest independent country there apart from the Native nations; it can claim Utah, Nebraska, Oklahoma; and beyond them Minnesota, Iowa, Missouri, Arkansas, Louisiana, Texas"; why != want {
		t.Errorf("got %q\nwant %q", why, want)
	}
	// Italy's own people and those of its colony; Texas isn't part of the land
	if tag, n := c.landSeller(d); tag != "Z0I" || n != 492000 {
		t.Errorf("the land is sold by %s with %d people", tag, n)
	}
	if note := c.purchaseNote(d); !strings.Contains(note, "most of them belong to Italy (Z0I, 0.49M people)") {
		t.Error(note)
	}

	// without its part of the coast of Texas the railway still goes there: the
	// other ways need more foreign land
	delete(c.w.Regions["STATE_TEXAS"], "Z03")
	if got := c.railway("Z03"); !reflect.DeepEqual(got, want.Route) {
		t.Errorf("got %v", got)
	}

	// too few people
	delete(c.w.Regions, "STATE_CALIFORNIA")
	if d, why := c.destiny(); d != nil || !strings.Contains(why, "New Korea (Z03) is the biggest independent country there apart from the Native nations, but it has only 0.19M people") {
		t.Errorf("%+v (%s)", d, why)
	}
	for _, tag := range []string{"Z03", "Z99"} {
		delete(c.w.Countries, tag)
	}
	if d, why := c.destiny(); d != nil || !strings.HasPrefix(why, "no independent country in what is now the United States and Canada") {
		t.Errorf("%+v (%s)", d, why)
	}
}

func TestDestinyFromElsewhere(t *testing.T) {
	// from the east it is the normal game's: the plains and the Southwest
	c := americas(
		&Country{Tag: "USA", Name: "Union", Capital: "STATE_OHIO", Cultures: []string{"yankee"}},
		&Country{Tag: "MEX", Name: "Maya", Capital: "STATE_SONORA", Cultures: []string{"yankee"}}) // bigger, but not there
	c.settle("USA", "yankee", "NEW_YORK 900000 x", "OHIO 900000 x", "ILLINOIS 9000 x")
	c.settle("MEX", "yankee", "SONORA 9000000 x", "TEXAS 1000 x", "CALIFORNIA 1000 x", "OREGON 1000 x", "COLORADO 1000 x")
	d, why := c.destiny()
	if d == nil || d.Country != "USA" || d.From != "east" || !reflect.DeepEqual(d.Frontier, []string{"STATE_COLORADO"}) ||
		!reflect.DeepEqual(d.Beyond, []string{"STATE_CALIFORNIA", "STATE_TEXAS"}) || d.Focus != "region_great_plains" && d.Focus != "region_pacific_coast" {
		t.Fatalf("%+v (%s)", d, why)
	}
	// through the capital, from one coast to the other
	if got, want := strings.Join(d.Route, " "), "STATE_CALIFORNIA STATE_NEVADA STATE_UTAH STATE_WYOMING STATE_NEBRASKA STATE_IOWA STATE_ILLINOIS STATE_OHIO STATE_NEW_YORK"; got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if tag, _ := c.landSeller(d); tag != "" {
		t.Errorf("%s isn't from overseas", tag)
	}
	if note := c.purchaseNote(d); !strings.Contains(note, "no power from overseas has any there") {
		t.Error(note)
	}

	// in the middle: short ways count more than own land far away
	c = americas(&Country{Tag: "Z11", Name: "Headdhetanwan", Capital: "STATE_OKLAHOMA", Cultures: []string{"yankee"}})
	c.settle("Z11", "yankee", "OKLAHOMA 2000000 xx", "COLORADO 9000 x", "KANSAS 9000 x", "UTAH 9000 x")
	if d, why = c.destiny(); d == nil || d.From != "east" || strings.Join(d.Route, " ") != "STATE_CALIFORNIA STATE_ARIZONA STATE_NEW_MEXICO STATE_OKLAHOMA STATE_TEXAS" {
		t.Errorf("%+v (%s)", d, why)
	}
	// a coast of its own is worth a detour of one state: Louisiana, not Texas
	c.settle("Z11", "yankee", "LOUISIANA 9000 x", "ARKANSAS 9000 x")
	if got := c.railway("Z11"); strings.Join(got[3:], " ") != "STATE_OKLAHOMA STATE_ARKANSAS STATE_LOUISIANA" {
		t.Errorf("got %v", got)
	}

	// in Canada: the prairies and the coast behind the mountains; the railway is
	// the Canadian Pacific
	c = americas(
		&Country{Tag: "CAN", Name: "Canada", Capital: "STATE_ONTARIO", Cultures: []string{"yankee"}},
		&Country{Tag: "Z70", Name: "Tribe", Type: "decentralized", Capital: "STATE_ALBERTA", Cultures: []string{"lenape"}})
	c.settle("CAN", "yankee", "ONTARIO 2000000 x", "SASKATCHEWAN 1000 x", "NEW_YORK 1000 x")
	c.settle("Z70", "lenape", "ALBERTA 1000 x", "MANITOBA 1000 x", "BRITISH_COLUMBIA 1000 x")
	if d, why = c.destiny(); d == nil || d.From != "canada" || d.Route != nil || !reflect.DeepEqual(d.Frontier, []string{"STATE_MANITOBA", "STATE_ALBERTA"}) ||
		!reflect.DeepEqual(d.Beyond, []string{"STATE_BRITISH_COLUMBIA"}) || d.Focus != "region_pacific_coast" {
		t.Errorf("%+v (%s)", d, why)
	}

	// a country that holds it all has nothing to claim, and no coast without neighbours
	c = americas(&Country{Tag: "USA", Name: "Union", Capital: "STATE_OHIO", Cultures: []string{"yankee"}})
	c.settle("USA", "yankee", "OHIO 2000000 x", "TEXAS 1000 x", "KANSAS 1000 x")
	c.adj = map[string][]string{}
	if d, why = c.destiny(); d == nil || d.Frontier != nil || d.Beyond != nil || d.Focus != "" || d.Route != nil || !strings.HasSuffix(why, "it holds all the land already") {
		t.Errorf("%+v (%s)", d, why)
	}
}
