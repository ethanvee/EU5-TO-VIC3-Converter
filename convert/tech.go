package convert

import (
	"eu5tovic3/pdx"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

// Technology from EU5 advances, as the ParadoxGameConverters EU5ToVic3 converter does it:
// age-weighted advances in three tracks (economy -> production, war -> military, the
// rest -> society); a country's percentile among all converted countries, scaled by
// how far into EU5's six ages it is, picks techs from data/official/tech_setup.txt.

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
	type scores struct{ prod, mil, soc float64 }
	sc := map[int64]scores{}
	age := map[int64]int{}
	any := false
	for _, id := range conv {
		ec := c.s.Countries[id]
		var s scores
		for _, a := range ec.AdvanceList {
			d := c.opt.Defs.Advances[a]
			if d == nil {
				continue
			}
			any = true
			if d.Age > age[id] {
				age[id] = d.Age
			}
			switch d.Category {
			case "mil":
				s.mil += float64(d.Age)
			case "dip":
				s.prod += float64(d.Age)
			default:
				s.soc += float64(d.Age)
			}
		}
		if ec.ScorePlace > 0 { // EU5 score place breaks ties
			bonus := 1.0 / float64(ec.ScorePlace)
			s.prod += bonus
			s.mil += bonus
			s.soc += bonus
		}
		sc[id] = s
	}
	if !any {
		return false
	}
	percentile := func(get func(scores) float64) map[int64]float64 {
		ids := append([]int64(nil), conv...)
		sort.SliceStable(ids, func(i, j int) bool { return get(sc[ids[i]]) < get(sc[ids[j]]) })
		out := map[int64]float64{}
		for i, id := range ids {
			out[id] = float64(i+1) / float64(len(ids)) * 100
		}
		return out
	}
	pProd := percentile(func(s scores) float64 { return s.prod })
	pMil := percentile(func(s scores) float64 { return s.mil })
	pSoc := percentile(func(s scores) float64 { return s.soc })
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
		give("production", pProd[id]*f, set)
		give("military", pMil[id]*f, set)
		give("society", pSoc[id]*f, set)
		cc.Techs = set
		// an equivalent vanilla tier, for the few things that still go by tier
		avg := (pProd[id] + pMil[id] + pSoc[id]) / 3 * f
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
	return true
}
