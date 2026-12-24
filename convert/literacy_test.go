package convert

import (
	"math"
	"testing"
)

func TestReaders(t *testing.T) {
	c := historicalWorld(
		&Country{Tag: "CHI", Kind: "converted", Literacy: 100},
		&Country{Tag: "TUR", Kind: "converted", Literacy: 60},
		&Country{Tag: "TRI", Kind: "native"})
	for _, r := range []struct {
		state, tag string
		people     int
	}{{"A", "CHI", 1000}, {"B", "CHI", 2000}, {"B", "TUR", 1000}, {"C", "TRI", 9000}, {"C", "XXX", 500}} {
		if c.w.Regions[r.state] == nil {
			c.w.Regions[r.state] = map[string]*RegionState{}
		}
		c.w.Regions[r.state][r.tag] = &RegionState{Total: r.people}
	}
	if c.readers(); math.Abs(c.w.Readers-0.9) > 1e-9 {
		t.Errorf("%.3f of the people can read, want 0.9", c.w.Readers)
	}
	c.w.Readers, c.opt.LiteracyEffects = 0, "vanilla"
	if c.readers(); c.w.Readers != 0 {
		t.Error("the rules are changed with LiteracyEffects = vanilla")
	}
	c = historicalWorld()
	if c.readers(); c.w.Readers != 0 {
		t.Error("readers without people")
	}
}
