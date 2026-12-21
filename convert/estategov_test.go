package convert

import (
	"reflect"
	"testing"
)

func TestRulingGroups(t *testing.T) {
	for _, c := range []struct {
		name string
		p    map[string]float64
		want []string
	}{
		{"nobles alone", map[string]float64{"crown_estate": 0.3, "nobles_estate": 0.46, "clergy_estate": 0.11, "burghers_estate": 0.07}, []string{"ig_landowners"}},
		{"close second", map[string]float64{"crown_estate": 0.4, "nobles_estate": 0.2, "burghers_estate": 0.19}, []string{"ig_landowners", "ig_petty_bourgeoisie"}},
		{"nobles and tribes together", map[string]float64{"nobles_estate": 0.1, "tribes_estate": 0.1, "clergy_estate": 0.15}, []string{"ig_landowners"}},
		{"crown and dhimmi rule nothing", map[string]float64{"crown_estate": 0.9, "dhimmi_estate": 0.1}, nil},
	} {
		if got := rulingGroups(c.p); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
