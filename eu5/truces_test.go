package eu5

import (
	"testing"

	"eu5tovic3/pdx"
)

func TestReadTruces(t *testing.T) {
	n := pdx.ParseString(`7 = {
	rivals_2 = { list = { { country = 9 } } }
	relations = {
		11 = { disposition = wary last_war = 1836.1.1 }
		12 = { last_war = 1836.1.1 war_score = 100 }
		13 = { last_war = 1836.1.1 war_score = -50 }
		14 = { last_war = 1830.1.1 war_score = 10 }
		15 = { last_war = 1822.1.2 war_score = 99 }
		16 = { last_war = 1836.12.1 war_score = 41 war = 838860814 }
		17 = { disposition = friendly }
	}
}`)
	s := &Save{Date: "1837.1.1"}
	s.readCountryDiplomacy(7, n[0])
	if len(s.Rivals) != 1 || s.Rivals[0] != [2]int64{7, 9} {
		t.Errorf("rivals %v", s.Rivals)
	}
	// five years, up to ten more by the war score; not a truce that ran out (14: 1836.1.1,
	// 15: 1836.12) nor one with a country they are at war with again
	want := []Truce{{7, 11, "1841.1.1"}, {7, 12, "1851.1.1"}, {7, 13, "1846.1.1"}}
	if len(s.Truces) != len(want) {
		t.Fatalf("truces %v, want %v", s.Truces, want)
	}
	for i, w := range want {
		if s.Truces[i] != w {
			t.Errorf("truce %v, want %v", s.Truces[i], w)
		}
	}
	if m := MonthsBetween("1837.2.15", "1841.1.1"); m != 47 {
		t.Errorf("%d months, want 47", m)
	}
}
