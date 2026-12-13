package output

import (
	"math"
	"testing"

	"eu5tovic3/convert"
)

func TestStateLiteracy(t *testing.T) {
	cc := &convert.Country{Tag: "AAA", Literacy: 60}
	regions := map[string]map[string]*convert.RegionState{
		"S1": {"AAA": {Total: 1000, Literacy: 90}},
		"S2": {"AAA": {Total: 3000, Literacy: 50}},
		"S3": {"AAA": {Total: 1000, Literacy: -1}},
	}
	ls := stateLiteracy(cc, []string{"S1", "S2", "S3"}, regions)
	avg := (1000*ls[0] + 3000*ls[1] + 1000*ls[2]) / 5000
	if math.Abs(avg-60) > 0.1 {
		t.Fatalf("country average %.2f, want 60 (%v)", avg, ls)
	}
	if !(ls[0] > ls[2] && ls[2] > ls[1]) {
		t.Fatalf("states lost their order: %v", ls)
	}
	cc.Literacy = 99
	ls = stateLiteracy(cc, []string{"S1", "S2", "S3"}, regions)
	for _, l := range ls {
		if l > 100 {
			t.Fatalf("over 100: %v", ls)
		}
	}
}
