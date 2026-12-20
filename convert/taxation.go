package convert

// Taxation = eu5: the tax law and tax level come from the EU5 estates
// (estate_manager, last month), instead of law_map.txt's votes, where every
// monarchy, republic and theocracy votes for land-based taxation.
//
//   - Tax law: where the burghers paid at least 40% of the estates' taxes
//     (a town and trade economy), per-capita taxation if the country has the
//     technology for it (currency standards); otherwise land-based taxation.
//     Tribes and hordes keep their consumption-based taxation. In the 1837 test
//     save about 40 countries passed 40%, near vanilla's 45 per-capita
//     countries in 1836.
//   - Tax level: what share of their taxable income the estates paid. From
//     80% high (about a fifth of the countries), under 45% low and under 25%
//     very low (vanilla sets low for Russia and China); in between none is
//     set and Victoria 3 uses its own default (medium), as for most vanilla
//     countries.
const (
	taxBurgherShare = 0.40
	taxHighRate     = 0.80
	taxLowRate      = 0.45
	taxVeryLowRate  = 0.25
)

// eu5Taxation returns the tax law for a country under Taxation = eu5 and sets
// its tax level; "" keeps the law the votes chose.
func (c *converter) eu5Taxation(cc *Country, have, techs map[string]bool) string {
	ec := cc.EU5
	if c.opt.Taxation != "eu5" || ec == nil || len(ec.EstateTaxPaid) == 0 {
		return ""
	}
	paid, taxable := 0.0, 0.0
	for k, v := range ec.EstateTaxPaid {
		paid += v
		taxable += ec.EstateTaxable[k]
	}
	if paid <= 0 || taxable <= 0 {
		return ""
	}
	switch r := paid / taxable; {
	case r >= taxHighRate:
		cc.TaxLevel = "high"
	case r < taxVeryLowRate:
		cc.TaxLevel = "very_low"
	case r < taxLowRate:
		cc.TaxLevel = "low"
	}
	if ec.Government == "tribe" || ec.Government == "steppe_horde" {
		return ""
	}
	law := "law_land_based_taxation"
	if ec.EstateTaxPaid["burghers_estate"]/paid >= taxBurgherShare && c.taxLawAllowed("law_per_capita_based_taxation", have, techs) {
		law = "law_per_capita_based_taxation"
	}
	if !c.taxLawAllowed(law, have, techs) {
		return ""
	}
	return law
}

func (c *converter) taxLawAllowed(law string, have, techs map[string]bool) bool {
	return c.tech.Laws[law] != nil && !c.lawBlocked(law, have, techs)
}

// logTaxation says what Taxation = eu5 did.
func (c *converter) logTaxation() {
	if c.opt.Taxation != "eu5" {
		return
	}
	laws, levels := map[string]int{}, map[string]int{}
	for _, cc := range c.w.Countries {
		if cc.EU5 == nil {
			continue
		}
		for _, l := range cc.Laws {
			if c.tech.LawGroup[l] == "lawgroup_taxation" {
				laws[l]++
			}
		}
		if cc.TaxLevel != "" {
			levels[cc.TaxLevel]++
		}
	}
	c.logf("Taxation = eu5: %d countries per-capita, %d land-based, %d consumption-based taxation; tax level high %d, low %d, very low %d, the rest Victoria 3's default (medium).",
		laws["law_per_capita_based_taxation"], laws["law_land_based_taxation"], laws["law_consumption_based_taxation"], levels["high"], levels["low"], levels["very_low"])
}
