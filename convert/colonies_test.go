package convert

import (
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func TestRecentColonies(t *testing.T) {
	// location, first owned, province, state, people
	locs := []struct {
		name, first, prov, state string
		people                   float64
	}{
		{"home", "1337.4.1", "x1", "STATE_A", 100},
		{"new_colony", "1800.5.1", "x2", "STATE_B", 60}, // 60% of STATE_B: a recent colony
		{"old_town", "1337.4.1", "x3", "STATE_B", 40},
		{"old_colony", "1650.1.1", "x4", "STATE_C", 50},   // 187 years ago
		{"small_colony", "1830.1.1", "x5", "STATE_D", 30}, // 30% of STATE_D
		{"big_town", "1337.4.1", "x6", "STATE_D", 70},
	}
	s := &eu5.Save{Date: "1837.2.15", Locations: map[int]*eu5.Location{}, Pops: map[int64]*eu5.Pop{}}
	c := &converter{
		s:    s,
		g:    &v3.Game{ProvinceState: map[string]string{}},
		w:    &World{ProvOwner: map[string]string{}, Regions: map[string]map[string]*RegionState{}},
		locW: map[string][]provWeight{},
		opt:  Options{ColonyConversion: "fading"},
		logf: func(string, ...any) {},
	}
	for i, l := range locs {
		s.Locations[i+1] = &eu5.Location{ID: i + 1, Name: l.name, FirstOwned: l.first, PopIDs: []int64{int64(i + 1)}}
		s.Pops[int64(i+1)] = &eu5.Pop{Size: l.people}
		c.locW[l.name] = []provWeight{{Prov: l.prov, W: 1}}
		c.g.ProvinceState[l.prov] = l.state
		c.w.ProvOwner[l.prov] = "Z00"
		if c.w.Regions[l.state] == nil {
			c.w.Regions[l.state] = map[string]*RegionState{"Z00": {State: l.state, Owner: "Z00"}}
		}
	}
	c.markRecentColonies()
	for st, want := range map[string]bool{"STATE_A": false, "STATE_B": true, "STATE_C": false, "STATE_D": false} {
		if got := c.w.Regions[st]["Z00"].RecentColony; got != want {
			t.Errorf("%s recent colony %v, want %v", st, got, want)
		}
	}
	c.w.Regions["STATE_B"]["Z00"].RecentColony = false
	c.opt.ColonyConversion = "off"
	c.markRecentColonies()
	if c.w.Regions["STATE_B"]["Z00"].RecentColony {
		t.Error("ColonyConversion = off marked a recent colony")
	}
}
