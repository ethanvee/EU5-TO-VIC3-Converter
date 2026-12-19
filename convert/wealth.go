package convert

import (
	"fmt"

	"eu5tovic3/eu5"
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
