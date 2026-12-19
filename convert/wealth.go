package convert

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"eu5tovic3/eu5"
	"eu5tovic3/mapping"
)

// WealthBase = economic (the default): the urban economy (industry, shipyards,
// construction, universities) follows where the EU5 wealth was, measured
// without EU5 control, which Victoria 3 has no counterpart for. Each EU5
// country's economic base (its wealth and population regardless of control, the
// number the game's Economic Base ranking shows) is spread over its locations by
// their possible tax (the tax base at full control). The countries keep their
// EU5 economic ranking, and a country with low control is no longer poorer here
// than it was in EU5. Locations of an owner without an economic base count their
// possible tax at the world's economic base per point of possible tax.
//
// WealthBase = tax is V1.24: the tax base the locations paid, which control lowers.

// wealthScores is the EU5 wealth of every state part, with a line for the log.
func (c *converter) wealthScores() (map[subKey]float64, string) {
	if c.opt.WealthBase == "tax" {
		return c.taxScores(), "Wealth: the urban economy follows the EU5 tax base (WealthBase = tax)."
	}
	potential := func(l *eu5.Location) float64 {
		if l.PossibleTax >= 0 {
			return l.PossibleTax
		}
		return l.TaxBase
	}
	pot := map[int64]float64{}
	for _, l := range c.s.Locations {
		if p := potential(l); p > 0 {
			pot[l.Owner] += p
		}
	}
	eb, ebPot, n := 0.0, 0.0, 0
	for id, p := range pot {
		if ec := c.s.Countries[id]; ec != nil && ec.EconomicBase > 0 {
			eb += ec.EconomicBase
			ebPot += p
			n++
		}
	}
	if eb <= 0 {
		return c.taxScores(), "Wealth: the save has no EU5 economic base, so the urban economy follows the EU5 tax base."
	}
	world := eb / ebPot
	out := map[subKey]float64{}
	for _, l := range c.s.Locations {
		p := potential(l)
		if p <= 0 {
			continue
		}
		w := p * world
		if ec := c.s.Countries[l.Owner]; ec != nil && ec.EconomicBase > 0 {
			w = ec.EconomicBase * p / pot[l.Owner]
		}
		for _, pw := range c.locW[l.Name] {
			st := c.g.ProvinceState[pw.Prov]
			o := c.w.ProvOwner[pw.Prov]
			if st != "" && o != "" {
				out[subKey{st, o}] += w * pw.W
			}
		}
	}
	return out, fmt.Sprintf("Wealth: the urban economy follows the EU5 economic base of %d countries (world %.0f), spread over their locations by possible tax, without control (WealthBase = economic).", n, eb)
}

// taxScores is the EU5 tax base of every state part (V1.24).
func (c *converter) taxScores() map[subKey]float64 {
	taxScore := map[subKey]float64{}
	for _, l := range c.s.Locations {
		if l.TaxBase <= 0 {
			continue
		}
		for _, pw := range c.locW[l.Name] {
			st := c.g.ProvinceState[pw.Prov]
			o := c.w.ProvOwner[pw.Prov]
			if st != "" && o != "" {
				taxScore[subKey{st, o}] += l.TaxBase * pw.W
			}
		}
	}
	return taxScore
}

// economicScale (WealthBase = economic) is how big the converted economy is:
// vanilla 1836 times the converted world's people against vanilla's, times the
// EU5 economic base per person against reference_economic_base_per_million in
// data/economy.txt. The reference is an EU5 world at the end of the game (1837),
// which should be as rich per person as Victoria 3's 1836; such a world with
// 10% more people than vanilla gets a 10% bigger economy, an earlier and
// poorer world a smaller one (x0.2 to x4, then EconomySize on top).
func (c *converter) economicScale(extra float64) (float64, bool) {
	owners := map[int64]bool{}
	for _, l := range c.s.Locations {
		owners[l.Owner] = true
	}
	eb := 0.0
	for id := range owners {
		if ec := c.s.Countries[id]; ec != nil && ec.EconomicBase > 0 {
			eb += ec.EconomicBase
		}
	}
	eu5Pop, van, conv := 0.0, 0.0, 0.0
	for _, m := range c.provPops {
		for _, v := range m {
			eu5Pop += v
		}
	}
	for _, v := range c.vanillaStateTotal {
		van += v
	}
	for _, regs := range c.w.Regions {
		for _, r := range regs {
			conv += float64(r.Total)
		}
	}
	if eb <= 0 || eu5Pop <= 0 || van <= 0 || conv <= 0 {
		return 0, false
	}
	ref := 0.0
	if kv, err := mapping.LoadKV(filepath.Join(c.opt.DataDir, "economy.txt")); err == nil {
		ref, _ = strconv.ParseFloat(strings.TrimSpace(kv["reference_economic_base_per_million"]), 64)
	}
	perM := eb / (eu5Pop / 1e6)
	if ref <= 0 {
		c.logf("Economy size: EU5 economic base %.1f per million people; no reference_economic_base_per_million in data/economy.txt, so the tax base decides.", perM)
		return 0, false
	}
	people, wealth := conv/van, perM/ref
	s := math.Max(0.2, math.Min(4, people*wealth))
	c.logf("Economy size: %.0fM people against vanilla's %.0fM (x%.3f) times EU5 economic base %.1f per million people against the reference %.1f (x%.3f) = x%.3f%s (WealthBase = economic).",
		conv/1e6, van/1e6, people, perM, ref, wealth, s, map[bool]string{true: "", false: fmt.Sprintf(", x%.2f extra from EconomySize", extra)}[extra == 1])
	return s * extra, true
}
