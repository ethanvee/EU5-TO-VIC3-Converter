package convert

import (
	"reflect"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func TestAcceptedCultures(t *testing.T) {
	build := func(mode string) *converter {
		return &converter{
			g: &v3.Game{},
			s: &eu5.Save{},
			w: &World{
				Order:       []string{"AAA"},
				CultureMap:  map[int]string{1: "dutch", 2: "frisian", 3: "flemish", 4: "walloon", 5: "eu5_zeelandic", 6: "eu5_limburgish", 7: "eu5_luxembourgish"},
				NewCultures: []*NewCulture{{Key: "eu5_zeelandic"}, {Key: "eu5_limburgish"}, {Key: "eu5_luxembourgish"}},
				Countries: map[string]*Country{"AAA": {Tag: "AAA", Kind: "converted",
					Cultures: []string{"dutch", "frisian", "flemish", "walloon"}, // countryCultures: main + three accepted
					EU5:      &eu5.Country{PrimaryCulture: 1, Accepted: []int{2, 3, 4, 5, 6}, Tolerated: []int{7}}}},
			},
			opt:  Options{AcceptedCultures: mode},
			logf: func(string, ...any) {},
		}
	}

	// all (default): every accepted culture is primary, tolerated get +10
	for _, mode := range []string{"all", "bogus"} {
		c := build(mode)
		c.applyAcceptedCultures()
		cc := c.w.Countries["AAA"]
		if want := []string{"dutch", "frisian", "flemish", "walloon", "eu5_zeelandic", "eu5_limburgish"}; !reflect.DeepEqual(cc.Cultures, want) {
			t.Errorf("%s: primary cultures %v, want %v", mode, cc.Cultures, want)
		}
		if want := map[string]int{"eu5_luxembourgish": ToleratedBonus}; !reflect.DeepEqual(cc.Acceptance, want) {
			t.Errorf("%s: acceptance %v, want %v", mode, cc.Acceptance, want)
		}
	}

	// primary (V1.24): the main culture and the first three accepted ones, nothing else
	c := build("primary")
	c.applyAcceptedCultures()
	cc := c.w.Countries["AAA"]
	if want := []string{"dutch", "frisian", "flemish", "walloon"}; !reflect.DeepEqual(cc.Cultures, want) || cc.Acceptance != nil {
		t.Errorf("primary: primary cultures %v, acceptance %v", cc.Cultures, cc.Acceptance)
	}
}
