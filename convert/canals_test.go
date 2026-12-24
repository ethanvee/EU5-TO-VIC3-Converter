package convert

import (
	"testing"

	"eu5tovic3/eu5"
)

// canalWorld: SEA holds both banks of Suez, INL and SML one each of Panama's.
func canalWorld() *converter {
	c := coastWorld()
	c.tech.BuildingReq = map[string][]string{"building_suez_canal": {"colonization"}}
	c.tech.BuildingGroup = map[string]string{"building_suez_canal": "bg_canals", "building_panama_canal": "bg_canals"}
	c.tech.Techs = map[string]bool{"colonization": true}
	c.tech.TierTechs = map[int]map[string]bool{}
	c.s.Locations = map[int]*eu5.Location{1: {ID: 1, Name: "suez", Owner: 2}, 2: {ID: 2, Name: "panama", Owner: 3}, 3: {ID: 3, Name: "kiel", Owner: 2}}
	c.eu5ToTag = map[int64]string{1: "INL", 2: "SEA", 3: "SML"}
	c.w.ProvOwner = map[string]string{"xC01060": "SEA", "x8ED45E": "SEA", "xD0EF40": "INL", "x910E14": "SML"}
	for _, cc := range c.w.Countries {
		cc.Techs = map[string]bool{}
	}
	c.w.Regions["STATE_SINAI"] = map[string]*RegionState{"SEA": {Total: 1000}}
	c.w.Regions["STATE_PANAMA"] = map[string]*RegionState{"INL": {Total: 9000}, "SML": {Total: 100}}
	return c
}

func TestDigCanals(t *testing.T) {
	built := func(c *converter) map[string]string {
		c.digCanals()
		out := map[string]string{}
		for st, owners := range c.w.Buildings {
			for o, bs := range owners {
				for _, b := range bs {
					if ty, lv := vanillaLevels(b.Node); c.tech.BuildingGroup[ty] == "bg_canals" {
						if lv != 1 || b.Node.Get("add_ownership").Get("country").Str("country", "") != "c:"+o {
							t.Errorf("a canal is one building of the state: %v", b.Node)
						}
						out[st] = o
					}
				}
			}
		}
		return out
	}
	// places without a canal, as in every save
	c := canalWorld()
	c.s.Canals = []eu5.Canal{{Location: 1}, {Location: 2, Fields: []string{"construction=5"}}}
	if got := built(c); len(got) != 0 || c.w.Canals != nil {
		t.Errorf("nobody dug a canal, but there are %v and %v", got, c.w.Canals)
	}
	// both dug, and one Victoria 3 doesn't have
	c = canalWorld()
	c.s.Canals = []eu5.Canal{{Location: 1, Open: true}, {Location: 2, Open: true}, {Location: 3, Open: true}}
	got := built(c)
	if len(got) != 2 || got["STATE_SINAI"] != "SEA" || got["STATE_PANAMA"] != "SML" {
		t.Errorf("canals %v, want SEA's in Sinai and, for its EU5 owner, SML's in Panama", got)
	}
	if len(c.w.Canals) != 2 || c.w.Canals[0] != "suez_canal_complete" || c.w.Canals[1] != "panama_canal_complete" {
		t.Errorf("global variables %v", c.w.Canals)
	}
	if x := c.w.Countries["SEA"].ExtraTechs; len(x) != 0 {
		t.Errorf("a canal that stands brings no technology: %v", x)
	}
	// the EU5 owner holds neither bank: the one with more people there
	c = canalWorld()
	c.s.Canals = []eu5.Canal{{Location: 2, Open: true}}
	c.s.Locations[2].Owner = 2
	if got := built(c); got["STATE_PANAMA"] != "INL" {
		t.Errorf("canals %v, want INL's in Panama", got)
	}
	c = canalWorld()
	c.opt.Canals = "vanilla"
	c.s.Canals = []eu5.Canal{{Location: 1, Open: true}}
	if got := built(c); len(got) != 0 {
		t.Errorf("Canals = vanilla digs %v", got)
	}
}
