package eu5

import (
	"reflect"
	"testing"

	"eu5tovic3/pdx"
)

func TestReadViews(t *testing.T) {
	n := pdx.ParseString(`7 = { relations = {
	7 = { disposition = friendly }
	8 = { disposition = friendly timed_biases = {
		Opinion = { { type = opinion_dynasties_marrying value = 37.5 } { type = opinion_insult value = -30 } }
		Antagonism = { { type = antagonism_peace_treaty_demands value = 44 } { type = antagonism_improve_relation value = -60 } }
		Trust = { { type = trust_alliance value = 5 } }
	} }
	9 = { last_war = 1836.1.1 war = 12 }
	10 = { export_tariff_opinion_penalty = -0.01 }
	11 = { disposition = rivals }
} }`)
	s := &Save{Countries: map[int64]*Country{7: {}, 8: {}, 9: {}, 10: {}}} // 11 is gone
	s.readViews(7, n[0])
	want := []View{{From: 7, To: 8, Attitude: "friendly", Opinion: 7.5, Antagonism: -16}, {From: 7, To: 9, AtWar: true}}
	if !reflect.DeepEqual(s.Views, want) {
		t.Errorf("views %+v, want %+v", s.Views, want)
	}
	s.Views = nil
	s.readViews(11, n[0])
	if s.Views != nil {
		t.Errorf("a country that is gone sees %v", s.Views)
	}
}
