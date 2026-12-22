package convert

import (
	"math"
	"strings"
)

// EU5 slaves as Victoria 3 slave pops (SlavePops = eu5). buildPops splits the
// slaves off; once the laws are final, settleSlaves frees those Victoria 3
// would not allow.

// provinceSlaves spreads the EU5 slaves over the Victoria 3 provinces, by EU5
// culture and religion like provPops. nil with SlavePops = free.
func (c *converter) provinceSlaves() map[string]map[[2]int]float64 {
	if c.opt.SlavePops == "free" {
		return nil
	}
	out := map[string]map[[2]int]float64{}
	for _, l := range c.s.Locations {
		for _, pid := range l.PopIDs {
			p := c.s.Pops[pid]
			if p == nil || p.Type != "slaves" || p.Size <= 0 {
				continue
			}
			for _, pw := range c.locW[l.Name] {
				if out[pw.Prov] == nil {
					out[pw.Prov] = map[[2]int]float64{}
				}
				out[pw.Prov][[2]int{p.Culture, p.Religion}] += p.Size * 1000 * pw.W
			}
		}
	}
	return out
}

// splitSlaves divides a pop of n people by the share of slaves in it. A part
// under 100 people is too small for a pop of its own and joins the other.
func splitSlaves(n int, share float64) (free, slaves int) {
	slaves = int(math.Round(float64(n) * min(max(share, 0), 1)))
	if slaves < 100 {
		return n, 0
	}
	if n-slaves < 100 {
		return 0, n
	}
	return n - slaves, slaves
}

func slaveryLaw(cc *Country) string {
	for _, l := range cc.Laws {
		switch l {
		case "law_slavery_banned", "law_legacy_slavery", "law_debt_slavery", "law_slave_trade", "law_colonial_slavery":
			return l
		}
	}
	return ""
}

// slavesAt counts the country's slave pops in incorporated states and in
// unincorporated ones.
func (c *converter) slavesAt(tag string) (home, colonies int) {
	for _, regs := range c.w.Regions {
		if r := regs[tag]; r != nil {
			for _, p := range r.Pops {
				if p.Slaves && r.Unincorporated {
					colonies += p.Size
				} else if p.Slaves {
					home += p.Size
				}
			}
		}
	}
	return home, colonies
}

// settleSlaves frees the slaves Victoria 3 would not allow: everywhere without
// a law for slavery, and in incorporated states under colonial slavery. They
// join the free people of their culture and religion.
func (c *converter) settleSlaves() {
	if c.opt.SlavePops == "free" {
		return
	}
	kept, freed, countries := 0, 0, map[string]int{}
	for _, st := range sortedKeys(c.w.Regions) {
		for _, tag := range sortedKeys(c.w.Regions[st]) {
			r := c.w.Regions[st][tag]
			law := ""
			if cc := c.w.Countries[tag]; cc != nil && cc.Kind == "converted" {
				law = slaveryLaw(cc)
			}
			allowed := law != "" && law != "law_slavery_banned" && (law != "law_colonial_slavery" || r.Unincorporated)
			n := 0
			for _, p := range r.Pops {
				if p.Slaves {
					n += p.Size
				}
			}
			switch {
			case n == 0:
			case allowed:
				kept += n
				countries[tag] += n
			default:
				freed += n
				r.Pops = freeSlaves(r.Pops)
			}
		}
	}
	for _, tag := range sortedKeys(countries) {
		c.report("slaves      %-4s %9d (%s)", tag, countries[tag], strings.TrimPrefix(slaveryLaw(c.w.Countries[tag]), "law_"))
	}
	c.logf("Slaves: %.2fM EU5 slaves in %d countries are slaves in Victoria 3; %.2fM are free because slavery is not allowed where they live.", float64(kept)/1e6, len(countries), float64(freed)/1e6)
}

func freeSlaves(pops []PopOut) []PopOut {
	at := map[[2]string]int{}
	var out []PopOut
	for _, p := range pops {
		p.Slaves = false
		k := [2]string{p.Culture, p.Religion}
		if i, ok := at[k]; ok {
			out[i].Size += p.Size
			continue
		}
		at[k] = len(out)
		out = append(out, p)
	}
	return out
}
