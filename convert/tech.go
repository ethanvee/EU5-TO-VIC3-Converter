package convert

import (
	"eu5tovic3/pdx"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

// Technology from EU5 advances, as the ParadoxGameConverters EU5ToVic3 converter does it:
// age-weighted advances in three tracks (production, military, society); a country's
// place among the converted countries (techrank.go), scaled by how far into EU5's six
// ages it is, picks techs from data/official/tech_setup.txt.

const eu5Ages = 6.0

type techTrack struct {
	techs []string
	at    []float64
}

func (c *converter) loadTechSetup() map[string]*techTrack {
	b, err := os.ReadFile(filepath.Join(c.opt.DataDir, "official", "tech_setup.txt"))
	if err != nil {
		return nil
	}
	out := map[string]*techTrack{}
	for _, n := range pdx.Parse(b) {
		if !n.IsBlock {
			continue
		}
		tr := &techTrack{}
		for _, ch := range n.Children {
			v, err := strconv.ParseFloat(ch.Value, 64)
			if err != nil || ch.Key == "" || !c.tech.Techs[ch.Key] {
				continue
			}
			tr.techs = append(tr.techs, ch.Key)
			tr.at = append(tr.at, v)
		}
		out[n.Key] = tr
	}
	return out
}

// setupTechs gives every converted country its technologies. Returns false when
// EU5 advance data is missing; the tier effects are used then.
func (c *converter) setupTechs(conv []int64) bool {
	setup := c.loadTechSetup()
	if len(setup) == 0 || c.opt.Defs == nil || len(c.opt.Defs.Advances) == 0 {
		return false
	}
	age := map[int64]int{}
	for _, id := range conv {
		for _, a := range c.s.Countries[id].AdvanceList {
			if d := c.opt.Defs.Advances[a]; d != nil && d.Age > age[id] {
				age[id] = d.Age
			}
		}
	}
	if len(age) == 0 {
		return false
	}
	var scores map[int64]techScore
	if c.opt.TechRanking == "world" {
		scores = c.scoresByWorld(conv)
	} else {
		scores = c.scoresBySize(conv)
	}
	give := func(track string, score float64, set map[string]bool) {
		tr := setup[track]
		if tr == nil {
			return
		}
		for i, t := range tr.techs {
			if score >= tr.at[i] {
				set[t] = true
			}
		}
	}
	for _, id := range conv {
		cc := c.w.Countries[c.eu5ToTag[id]]
		if cc == nil {
			continue
		}
		f := math.Max(0, math.Min(1, float64(age[id])/eu5Ages))
		set := map[string]bool{}
		s := scores[id]
		give("production", s.prod*f, set)
		give("military", s.mil*f, set)
		give("society", s.soc*f, set)
		cc.Techs = set
		// an equivalent vanilla tier, for the few things that still go by tier
		avg := (s.prod + s.mil + s.soc) / 3 * f
		switch {
		case avg >= 95:
			cc.TechTier = 1
		case avg >= 80:
			cc.TechTier = 2
		case avg >= 63:
			cc.TechTier = 3
		case avg >= 30:
			cc.TechTier = 4
		case avg >= 19:
			cc.TechTier = 5
		default:
			cc.TechTier = 6
		}
	}
	c.logTechRanking(conv, scores)
	return true
}
