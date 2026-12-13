package convert

import (
	"math"
	"strings"
)

// Subsistence farms and starvation.
//
// In Victoria 3 a peasant without a job in a building works the state's
// subsistence farm. Its size is the arable land the farms, plantations and
// ranches leave free, and each level employs 5,000 working adults (a quarter of
// the people: WORKING_ADULT_RATIO_BASE = 0.25), so one point of arable land
// feeds 20,000 people. People with neither a building job nor a subsistence
// farm earn nothing and starve.
//
// raiseArableLand (before the buildings) gives crowded states room for at most
// 25,000 people per point; fitArableToJobs (after them) checks every state
// again: arable land = the levels of the buildings that use arable land + one
// subsistence level for every 5,000 working adults without a building job,
// plus 20 % so the farms aren't full to the last man.

const (
	subsistenceWorkers = 5000
)

// buildingLevels is the total of levels in a create_building block.
func buildingLevels(b *buildingOut) (string, int) {
	t := strings.Trim(b.Node.Str("building", ""), "\"")
	n := 0
	for _, o := range b.Node.Get("add_ownership").Kids() {
		n += o.Int("levels", 0)
	}
	if n == 0 {
		n = b.Node.Int("level", 0)
	}
	return t, n
}

func (c *converter) fitArableToJobs() {
	raised, extra := 0, 0
	for _, st := range sortedKeys(c.w.Regions) {
		s := c.g.States[st]
		if s == nil || s.Node == nil {
			continue
		}
		arableOK := map[string]bool{}
		for _, b := range s.Node.ListOf("arable_resources") {
			arableOK[strings.Trim(b, "\"")] = true
		}
		pop := 0
		for _, r := range c.w.Regions[st] {
			pop += r.Total
		}
		jobs, agri := 0.0, 0
		for _, bs := range c.w.Buildings[st] {
			for _, b := range bs {
				t, n := buildingLevels(b)
				if arableOK[t] {
					agri += n
				}
				if militaryBuilding[t] {
					continue // soldiers aren't counted here: a barracks level is a battalion, not 5,000 jobs
				}
				jobs += float64(n) * c.tech.BuildingJobs[t]
			}
		}
		workers := float64(pop) * workingAdultRatio
		jobless := math.Max(0, workers-jobs)
		need := agri + int(math.Ceil(jobless*1.2/subsistenceWorkers))
		have := s.Node.Int("arable_land", 0)
		if v, ok := c.w.Arable[st]; ok {
			have = v
		}
		if need > have {
			c.w.Arable[st] = need
			raised++
			extra += need - have
			c.report("food     %-28s %9d people, %7.0f building jobs, %4d farm levels: arable land %d -> %d", st, pop, jobs, agri, have, need)
		}
	}
	if raised > 0 {
		c.logf("Food: %d more states get extra arable land (+%d) so that everyone without a building job has a subsistence farm to work (farm levels + one level per 5,000 jobless workers + 20%%).", raised, extra)
	}
}
