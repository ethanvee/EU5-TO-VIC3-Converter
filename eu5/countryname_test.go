package eu5

import (
	"testing"

	"eu5tovic3/pdx"
)

func TestCountryName(t *testing.T) {
	for _, x := range []struct{ in, key, custom, base string }{
		{`country_name=FRA`, "FRA", "", ""},
		{`country_name={ name="KOR" key={ Custom_Name="New Korea" } }`, "KOR", "New Korea", ""},
		{`country_name={ name="revolutionary_rebel_country" key={ Adjective="revolutionary_rebel_country_adjective" } bases={ Base=PRO } }`, "revolutionary_rebel_country", "", "PRO"},
		{`flag=FRA`, "", "", ""},
	} {
		n := &pdx.Node{IsBlock: true, Children: pdx.Parse([]byte(x.in))}
		if key, custom, base := countryName(n); key != x.key || custom != x.custom || base != x.base {
			t.Errorf("%s: %q %q %q, want %q %q %q", x.in, key, custom, base, x.key, x.custom, x.base)
		}
	}
}
