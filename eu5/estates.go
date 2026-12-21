package eu5

import "eu5tovic3/pdx"

// readEstates reads each country's estates from estate_manager: what each estate
// earned last month that the crown could tax, and what it paid. Returns how many it read.
func (s *Save) readEstates(b []byte, idx map[string]pdx.Span) int {
	sp, ok := idx["estate_manager"]
	if !ok {
		return 0
	}
	dsp, ok := pdx.FindChildSpan(b, sp, "database")
	if !ok {
		return 0
	}
	n := 0
	pdx.ForEachEntry(b, dsp, func(k string, e *pdx.Node) {
		if !e.IsBlock {
			return
		}
		c := s.Countries[atoi64(e.Str("country", "-1"))]
		t := e.Str("estate_type", "")
		if c == nil || t == "" {
			return
		}
		lm := e.Get("last_month")
		if c.EstateTaxable == nil {
			c.EstateTaxable, c.EstateTaxPaid = map[string]float64{}, map[string]float64{}
		}
		c.EstateTaxable[t] += lm.Float("taxable_income", 0)
		c.EstateTaxPaid[t] += lm.Float("paid_taxes", 0)
		if c.EstateGold == nil {
			c.EstateGold = map[string]float64{}
		}
		c.EstateGold[t] += e.Float("gold", 0)
		n++
	})
	return n
}
