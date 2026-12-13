package eu5

import (
	"testing"

	"eu5tovic3/pdx"
)

func TestReadRoads(t *testing.T) {
	text := []byte("road_network={ { 1 2 gravel_road } { from=2 to=3 type=railroad }\nroad_network={ { from=3 to=4 type=modern_road_type } } 4={ 5=paved_road } { 1 99 paved_road } }\nother=1\n")
	s := &Save{Locations: map[int]*Location{1: {}, 2: {}, 3: {}, 4: {}, 5: {}}}
	s.readRoads(text, pdx.IndexTopLevel(text))
	if len(s.Roads) != 4 {
		t.Fatalf("got %d roads: %+v (%s)", len(s.Roads), s.Roads, s.RoadInfo)
	}
	want := map[[2]int]int{{1, 2}: 1, {2, 3}: 4, {4, 5}: 2, {3, 4}: 3}
	for _, r := range s.Roads {
		if want[[2]int{r.A, r.B}] != r.Level {
			t.Errorf("road %+v", r)
		}
	}
}
