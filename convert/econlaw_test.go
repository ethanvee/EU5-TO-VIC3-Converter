package convert

import (
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

// Burghers earning 26% bring interventionism even in a traditional society;
// laissez-faire still takes 40%.
func TestEconLawBurghers(t *testing.T) {
	c := &converter{tech: &v3.TechData{Laws: map[string]*v3.LawDef{
		"law_laissez_faire":   {Group: "lawgroup_economic_system"},
		"law_interventionism": {Group: "lawgroup_economic_system"},
		"law_traditionalism":  {Group: "lawgroup_economic_system"},
	}}}
	for _, x := range []struct {
		burghers     float64
		intent, want string
	}{
		{25, "", ""}, // the votes decide
		{27, "", "law_interventionism"},
		{39, "free", "law_interventionism"},
		{41, "free", "law_laissez_faire"},
	} {
		ec := &eu5.Country{
			Values:        map[string]float64{"capital_economy_vs_traditional_economy": 90},
			EstateTaxable: map[string]float64{"burghers_estate": x.burghers, "nobles_estate": 100 - x.burghers},
		}
		if got := c.econLaw(ec, nil, x.intent, "law_traditionalism", map[string]bool{}, map[string]bool{}); got != x.want {
			t.Errorf("burghers %v%%, trade %q: %q, want %q", x.burghers, x.intent, got, x.want)
		}
	}
}
