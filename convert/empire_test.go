package convert

import (
	"reflect"
	"testing"

	"eu5tovic3/eu5"
)

func empireWorld() *converter {
	c := &converter{
		s: &eu5.Save{Organizations: []eu5.Organization{
			{Type: "league", Leader: 2, Members: []int64{2, 3}},
			{Type: "hre", Leader: 1, Members: []int64{1, 4, 2, 3, 5, 6, 7, 8, 99}, Color: [3]int{178, 148, 89}, Created: "962.2.2",
				Laws: map[string]string{"power_of_the_emperor_law": "kaisertum_policy", "imperial_religion": "hre_religion_catholic", "landfriede_law": "no_landfriede_policy"}},
		}},
		w:        &World{Countries: map[string]*Country{}},
		eu5ToTag: map[int64]string{1: "EMP", 2: "BBB", 3: "CCC", 4: "DDD", 5: "EEE", 6: "FFF", 7: "BBB", 8: "NAT", 9: "OUT", 10: "SUB"},
		logf:     func(string, ...any) {},
	}
	for id, tag := range c.eu5ToTag {
		if id != 7 { // merged into BBB, which is another country of the Empire
			c.w.Countries[tag] = &Country{Tag: tag, Name: tag, Type: "recognized", EU5: &eu5.Country{ID: id}}
		}
	}
	c.w.Countries["NAT"].Type = "decentralized"
	c.w.Pacts = []Pact{
		{First: "BBB", Second: "CCC", Type: "vassal"},     // a member under a member
		{First: "OUT", Second: "DDD", Type: "puppet"},     // a member under an outsider
		{First: "CCC", Second: "SUB", Type: "tributary"},  // an outsider under a member's subject
		{First: "EEE", Second: "EMP", Type: "truce"},      // no overlord
		{First: "FFF", Second: "EMP", Type: "rivalry"},    // no overlord
		{First: "EMP", Second: "FFF", Type: "alliance"},   // no overlord
		{First: "OUT", Second: "BBB", Type: "friendship"}, // no overlord
	}
	return c
}

func TestHolyRomanEmpire(t *testing.T) {
	c := empireWorld()
	c.holyRomanEmpire()
	want := &Empire{Leader: "EMP", Members: []string{"BBB", "EEE", "FFF"}, Size: 6, Color: [3]int{178, 148, 89}, Founded: "962.2.2",
		Authority: 1, Principle: "principle_sacred_civics_1", OneFaith: true}
	if !reflect.DeepEqual(c.w.Empire, want) {
		t.Errorf("got  %+v\nwant %+v", c.w.Empire, want)
	}

	off := empireWorld()
	off.opt.HolyRomanEmpire = "off"
	off.holyRomanEmpire()
	if off.w.Empire != nil {
		t.Error("HolyRomanEmpire = off still makes the bloc")
	}

	// an emperor who is somebody's subject can't lead a power bloc
	sub := empireWorld()
	sub.w.Pacts = append(sub.w.Pacts, Pact{First: "OUT", Second: "EMP", Type: "personal_union"})
	sub.holyRomanEmpire()
	if sub.w.Empire != nil {
		t.Errorf("a subject leads the Empire: %+v", sub.w.Empire)
	}

	// no emperor, or nobody but him
	none := empireWorld()
	none.s.Organizations[1].Leader = -1
	none.holyRomanEmpire()
	alone := empireWorld()
	alone.s.Organizations[1].Members = []int64{1, 4}
	alone.holyRomanEmpire()
	if none.w.Empire != nil || alone.w.Empire != nil {
		t.Errorf("an Empire without emperor or princes: %+v, %+v", none.w.Empire, alone.w.Empire)
	}
}

func TestImperialLaws(t *testing.T) {
	type out struct {
		authority int
		principle string
		oneFaith  bool
	}
	for _, x := range []struct {
		laws map[string]string
		want out
	}{
		{nil, out{1, "", false}},
		{map[string]string{"power_of_the_emperor_law": "holy_roman_figurehead_policy", "imperial_religion": "hre_religion_christian"}, out{1, "", false}},
		{map[string]string{"imperial_religion": "hre_religion_lutheran"}, out{1, "principle_sacred_civics_1", true}},
		{map[string]string{"imperial_religion": "hre_religion_catholic", "imperial_diet_law": "hre_early_imperial_diet_policy"}, out{1, "principle_creative_legislature_1", true}},
		{map[string]string{"imperial_diet_law": "no_imperial_diet_policy", "perpetual_diet_law": "no_perpetual_diet_policy"}, out{1, "", false}},
		{map[string]string{"power_of_the_emperor_law": "improved_imperial_authority_policy", "landfriede_law": "landfriede_policy", "imperial_diet_law": "hre_early_imperial_diet_policy"}, out{2, "principle_defensive_cooperation_1", false}},
		{map[string]string{"power_of_the_emperor_law": "renovatio_policy"}, out{3, "", false}},
	} {
		var got out
		got.authority, got.principle, got.oneFaith = imperialLaws(x.laws)
		if got != x.want {
			t.Errorf("%v: %+v, want %+v", x.laws, got, x.want)
		}
	}
}

// A truce is no reason to miss the great power legacy: only subjects do.
func TestLegacyWithTruce(t *testing.T) {
	c := &converter{w: &World{Countries: map[string]*Country{}, Order: []string{"AAA", "BBB", "CCC"},
		Pacts: []Pact{{First: "BBB", Second: "AAA", Type: "truce", Months: 12}, {First: "AAA", Second: "CCC", Type: "vassal"}}}, logf: func(string, ...any) {}}
	c.opt.GreatPowerLegacy = 8
	for i, tag := range c.w.Order {
		c.w.Countries[tag] = &Country{Tag: tag, Kind: "converted", Type: "recognized", EU5: &eu5.Country{GreatPower: true, GreatPowerScore: float64(100 - i)}}
	}
	c.greatPowerLegacy()
	if a, b, s := c.w.Countries["AAA"].PrestigeLegacy, c.w.Countries["BBB"].PrestigeLegacy, c.w.Countries["CCC"].PrestigeLegacy; a != 120 || b != 119 || s != 0 {
		t.Errorf("legacy %d %d %d", a, b, s)
	}
}
