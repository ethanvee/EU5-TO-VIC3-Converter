package convert

import (
	"slices"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func TestLargestRemainder(t *testing.T) {
	for _, x := range []struct {
		n      int
		weight map[string]float64
		want   map[string]int
	}{
		{10, map[string]float64{"a": 5, "b": 3, "c": 2}, map[string]int{"a": 5, "b": 3, "c": 2}},
		{4, map[string]float64{"a": 5, "b": 3, "c": 2}, map[string]int{"a": 2, "b": 1, "c": 1}},
		{1, map[string]float64{"a": 1, "b": 1}, map[string]int{"a": 1}},
		{2, map[string]float64{"a": 1, "b": 0}, map[string]int{"a": 2}},
		{0, map[string]float64{"a": 1}, map[string]int{}},
		{3, map[string]float64{}, map[string]int{}},
	} {
		got := map[string]int{}
		for _, p := range largestRemainder(x.n, x.weight) {
			got[p.key] = p.n
		}
		if len(got) != len(x.want) {
			t.Errorf("largestRemainder(%d, %v) = %v, want %v", x.n, x.weight, got, x.want)
			continue
		}
		for k, n := range x.want {
			if got[k] != n {
				t.Errorf("largestRemainder(%d, %v) = %v, want %v", x.n, x.weight, got, x.want)
			}
		}
	}
}

// A country with one university in each of ten states has as many as a country
// with ten in two states, so it gets as many levels; between all states at once
// it got none.
func TestByCountry(t *testing.T) {
	score := map[subKey]float64{{"T1", "TWO"}: 5, {"T2", "TWO"}: 5}
	for _, st := range []string{"S0", "S1", "S2", "S3", "S4", "S5", "S6", "S7", "S8", "S9"} {
		score[subKey{st, "TEN"}] = 1
	}
	// wealth without a university: counts for the country, gets no level itself
	share := map[subKey]float64{{"RICH", "TEN"}: 4, {"RICH", "TWO"}: 4, {"ONLY", "NON"}: 1}
	for k, s := range score {
		share[k] = s
	}
	all := func(subKey) bool { return true }
	sum := func(placed map[subKey]int) map[string]int {
		by := map[string]int{}
		for k, n := range placed {
			by[k.o] += n
		}
		return by
	}
	took := 0
	placed := byCountry(6, share, score, all, func(subKey) { took++ })
	if by := sum(placed); by["TEN"] != 3 || by["TWO"] != 3 || by["NON"] != 0 || took != 6 {
		t.Errorf("byCountry = %v (%d taken), want 3 each", by, took)
	}
	for k := range placed {
		if k.st == "RICH" {
			t.Errorf("%s got a university without one in EU5", k.o)
		}
	}
	// a country without any EU5 university gets its share for its wealth
	if by := sum(byCountry(29, share, score, all, func(subKey) {})); by["NON"] != 1 || by["TEN"] != 14 || by["TWO"] != 14 {
		t.Errorf("byCountry(29) = %v", by)
	}
	// without the technology nothing fits, so the others get those levels
	if by := sum(byCountry(6, share, score, func(k subKey) bool { return k.o != "TWO" }, func(subKey) {})); by["TEN"] != 6 || by["TWO"] != 0 {
		t.Errorf("byCountry without TWO = %v", by)
	}
	// each state has room for one: the rest is not placed, and it ends
	room := map[subKey]int{}
	placed = byCountry(20, share, score, func(k subKey) bool { return k.o != "NON" && room[k] < 1 }, func(k subKey) { room[k]++ })
	if by := sum(placed); by["TEN"] != 11 || by["TWO"] != 3 {
		t.Errorf("byCountry with room for one each = %v, want all 14 states filled", by)
	}
	if len(byCountry(5, nil, nil, all, func(subKey) {})) != 0 {
		t.Error("byCountry without states placed something")
	}
}

func TestLearningPlaces(t *testing.T) {
	schools := map[string]bool{"university": true, "madrasa": true, "medical_school": true}
	got := learningPlaces([]eu5.Building{
		{Type: "madrasa", Level: 1, Location: 1}, {Type: "university", Level: 1, Location: 1}, {Type: "medical_school", Level: 1, Location: 1},
		{Type: "madrasa", Level: 1, Location: 2}, {Type: "medical_school", Level: 1, Location: 2},
		{Type: "library", Level: 1, Location: 3},
		{Type: "university", Level: 0, Location: 4},
	}, schools)
	if len(got) != 2 || got[1] != 1 || got[2] != schoolShare {
		t.Errorf("learningPlaces = %v, want 1 for the university town and %v for the school", got, schoolShare)
	}
}

func TestGrantAcademia(t *testing.T) {
	unis := func(loc, n int) []eu5.Building {
		var out []eu5.Building
		for i := range n {
			out = append(out, eu5.Building{Type: "university", Level: 1, Location: loc + i})
		}
		return out
	}
	for _, x := range []struct {
		name, mode, economy string
		n                   int
		techs, want         []string
	}{
		{"five", "countries", "eu5", 5, []string{"rationalism"}, []string{"academia"}},
		{"five, without rationalism", "countries", "eu5", 5, nil, []string{"rationalism", "academia"}},
		{"four", "countries", "eu5", 4, []string{"rationalism"}, nil},
		{"has it", "countries", "eu5", 5, []string{"rationalism", "academia"}, nil},
		{"old way", "states", "eu5", 5, []string{"rationalism"}, nil},
		{"vanilla buildings", "countries", "vanilla", 5, []string{"rationalism"}, nil},
	} {
		c := &converter{
			opt:  Options{Universities: x.mode, Economy: x.economy},
			s:    &eu5.Save{Locations: map[int]*eu5.Location{}, Buildings: unis(1, x.n)},
			w:    &World{ProvOwner: map[string]string{"xA": "AAA", "xB": "BBB"}},
			locW: map[string][]provWeight{"loc": {{"xA", 1}}},
			tech: &v3.TechData{Techs: map[string]bool{"rationalism": true, "academia": true}, TechReq: map[string][]string{"academia": {"rationalism"}}},
		}
		for i := 1; i <= x.n; i++ {
			c.s.Locations[i] = &eu5.Location{Name: "loc"}
		}
		cc := &Country{Tag: "AAA", Kind: "converted", EU5: &eu5.Country{}, Techs: map[string]bool{}}
		for _, k := range x.techs {
			cc.Techs[k] = true
		}
		c.grantAcademia(cc)
		if !slices.Equal(cc.ExtraTechs, x.want) {
			t.Errorf("%s: got %v, want %v", x.name, cc.ExtraTechs, x.want)
		}
		other := &Country{Tag: "BBB", Kind: "converted", EU5: &eu5.Country{}, Techs: map[string]bool{}}
		if c.grantAcademia(other); len(other.ExtraTechs) != 0 {
			t.Errorf("%s: a country without universities got %v", x.name, other.ExtraTechs)
		}
	}
}
