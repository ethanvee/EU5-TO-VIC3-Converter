package convert

import (
	"regexp"
	"slices"
	"strings"

	"eu5tovic3/eu5"
)

// HolyRomanEmpire = power_bloc (the default): the Holy Roman Empire of the EU5
// save becomes a Victoria 3 power bloc of its own kind.
//
//   - The emperor leads it, whatever the rank of his country. Every independent
//     member of the Empire belongs to it; subjects come with their overlord.
//   - Victoria 3's own kinds of power bloc fall apart with this many members:
//     each one takes 2 cohesion, so 90 princes would leave none. The Empire has
//     its own (output/empire.go), which stays together while the emperor is
//     respected.
//   - Old ties hold the princes at first and fade over five years, so that the
//     loosest of them leave one by one instead of all in the first weeks.
//   - EU5's law on the power of the emperor sets how far the emperor's own
//     principle has come; the law on private war, the diet or the imperial
//     religion gives a second one.
//
// HolyRomanEmpire = off leaves it out (V1.24).

// Empire is the Holy Roman Empire in the converted world.
type Empire struct {
	Leader  string   // the emperor
	Members []string // the other independent members
	Size    int      // countries in it at the start, with the subjects of members
	Color   [3]int
	Founded string // date
	// Authority is the level of the emperor's principle: 1-3
	Authority int
	// Principle is the second principle, from the imperial laws ("" = none)
	Principle string
	// OneFaith: the Empire has a single religion by law
	OneFaith bool
}

// imperialAuthority: EU5's policies on the power of the emperor that go
// further than the old kingship.
var imperialAuthority = map[string]int{
	"improved_imperial_authority_policy": 2,
	"revoke_privilegia_policy":           3,
	"renovatio_policy":                   3,
}

var saveDate = regexp.MustCompile(`^\d{1,4}\.\d{1,2}\.\d{1,2}$`)

// imperialLaws reads the Empire's laws.
func imperialLaws(laws map[string]string) (authority int, principle string, oneFaith bool) {
	authority = max(1, imperialAuthority[laws["power_of_the_emperor_law"]])
	has := func(law string) bool { return laws[law] != "" && !strings.HasPrefix(laws[law], "no_") }
	faith := laws["imperial_religion"]
	oneFaith = faith != "" && faith != "hre_religion_christian"
	switch {
	case has("landfriede_law"):
		principle = "principle_defensive_cooperation_1" // members don't go to war with each other
	case has("imperial_diet_law"), has("perpetual_diet_law"):
		principle = "principle_creative_legislature_1"
	case oneFaith:
		principle = "principle_sacred_civics_1"
	}
	return authority, principle, oneFaith
}

// overlords: subject -> overlord, from the pacts.
func (c *converter) overlords() map[string]string {
	out := map[string]string{}
	for _, p := range c.w.Pacts {
		switch p.Type {
		case "alliance", "friendship", "relations", "rivalry", "defensive_pact", "truce":
		default:
			out[p.Second] = p.First
		}
	}
	return out
}

func (c *converter) holyRomanEmpire() {
	if c.opt.HolyRomanEmpire == "off" {
		return
	}
	for i := range c.s.Organizations {
		if o := &c.s.Organizations[i]; o.Type == "hre" {
			c.w.Empire = c.empire(o)
			return
		}
	}
}

func (c *converter) empire(o *eu5.Organization) *Empire {
	over := c.overlords()
	// the Victoria 3 country of an EU5 country that can be in a power bloc
	country := func(id int64) string {
		tag := c.eu5ToTag[id]
		cc := c.w.Countries[tag]
		if cc == nil || cc.EU5 == nil || cc.EU5.ID != id || cc.Type == "decentralized" {
			return ""
		}
		return tag
	}
	e := &Empire{Leader: country(o.Leader), Color: o.Color, Founded: o.Created}
	var members []string
	for _, id := range o.Members {
		if tag := country(id); tag != "" && over[tag] == "" {
			members = append(members, tag)
		}
	}
	switch {
	case e.Leader == "":
		c.report("Holy Roman Empire: no power bloc, it has no emperor in the converted world")
		return nil
	case !slices.Contains(members, e.Leader):
		c.report("Holy Roman Empire: no power bloc, its emperor (%s) is the subject of another country", e.Leader)
		return nil
	case len(members) < 2:
		c.report("Holy Roman Empire: no power bloc, only its emperor (%s) is left", e.Leader)
		return nil
	}
	slices.Sort(members)
	members = slices.Compact(members)
	for _, tag := range members {
		if tag != e.Leader {
			e.Members = append(e.Members, tag)
		}
	}
	for tag := range c.w.Countries {
		top := tag
		for n := 0; over[top] != "" && n < 10; n++ {
			top = over[top]
		}
		if slices.Contains(members, top) {
			e.Size++
		}
	}
	if !saveDate.MatchString(e.Founded) {
		e.Founded = "962.2.2"
	}
	e.Authority, e.Principle, e.OneFaith = imperialLaws(o.Laws)
	c.logf("Holy Roman Empire: a power bloc of %d countries under %s.", e.Size, c.w.Countries[e.Leader].Name)
	c.report("Holy Roman Empire: power bloc led by %s with %d independent members (%d countries with their subjects), emperor's authority %d of 3, second principle %q: %s",
		e.Leader, len(e.Members), e.Size, e.Authority, e.Principle, strings.Join(e.Members, " "))
	return e
}
