package output

import (
	"testing"

	"eu5tovic3/pdx"
)

func TestWrittenFor1836(t *testing.T) {
	for _, tt := range []struct {
		name, text string
		want       bool
	}{
		{"every country, by its laws", `every_country = { limit = { NOT = { has_law_or_variant = law_type:law_slavery_banned } } ig:ig_landowners ?= { add_ideology = ideology_pro_slavery } }`, false},
		{"every country but one of 1836", `every_country = { limit = { country_has_monarchy_law = no NOT = { c:BIC ?= this } } ig:ig_intelligentsia ?= { add_ideology = ideology_republican } }`, false},
		{"one country", `c:SPA ?= { add_treasury = 5 }`, true},
		{"every country, picked by tag", `every_country = { limit = { c:SPA ?= this } add_treasury = 5 }`, true},
		{"overlord of 1836 inside a NOT", `every_country = { limit = { NOT = { any_overlord_or_above = { c:SPA ?= this } } } add_treasury = 5 }`, true},
		{"a culture", `every_country = { limit = { country_has_primary_culture = cu:polish } add_treasury = 5 }`, true},
		{"a state", `s:STATE_LAOS.region_state:DAI = { add_devastation = 10 }`, true},
	} {
		if got := writtenFor1836(pdx.Parse([]byte(tt.text))[0]); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
