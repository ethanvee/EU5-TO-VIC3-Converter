package convert

import (
	"fmt"
	"strings"
)

// vanillaStartTechs are what vanilla's starting tiers 1-5 all have.
var vanillaStartTechs = []string{"international_trade", "manufacturies", "military_drill", "rationalism", "tech_bureaucracy"}

// startingTech gives settled countries (not tribes or hordes) vanilla's
// basic technologies, for StartingTech = vanilla.
func (c *converter) startingTech(cc *Country) {
	if c.opt.StartingTech != "vanilla" || cc.EU5 == nil || cc.EU5.Government == "tribe" || cc.EU5.Government == "steppe_horde" {
		return
	}
	techs := map[string]bool{}
	for t := range c.techsOf(cc) {
		techs[t] = true
	}
	for _, t := range vanillaStartTechs {
		c.grantTech(cc, techs, t)
	}
}

// logStartingTech says how many countries StartingTech = vanilla gave each
// technology.
func (c *converter) logStartingTech() {
	if c.opt.StartingTech != "vanilla" {
		return
	}
	for _, t := range vanillaStartTechs {
		if !c.tech.Techs[t] {
			c.logf("WARNING: StartingTech = vanilla: Victoria 3 has no technology %s, so no country gets it.", t)
		}
	}
	n := map[string]int{}
	for _, cc := range c.w.Countries {
		for _, t := range cc.ExtraTechs {
			n[t]++
		}
	}
	var s []string
	for _, t := range sortedKeys(n) {
		s = append(s, fmt.Sprintf("%s %d", t, n[t]))
	}
	c.logf("StartingTech = vanilla: countries given each technology (with SocietalValues' international trade and republics' democracy): %s.", strings.Join(s, ", "))
}
