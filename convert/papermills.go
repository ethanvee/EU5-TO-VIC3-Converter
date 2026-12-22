package convert

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"eu5tovic3/pdx"
)

// What the paper mills need to work (part of Bureaucracy = enough, see
// bureaucracy.go).
//
// supplyPaper gives countries the mills for their administrations, but a mill
// uses 30 wood. In a test game of December 2026 (1836-1871) the buildings of
// the converted world used 1.73 times the wood they made at the start (vanilla
// 1836: 1.36), and 52 of its 79 markets made less than half of theirs (vanilla:
// 16 of 47). Mills on sulfite pulping also want sulfur. Vanilla starts Britain,
// which has none, with imports of it; the converted world starts without trade.
// England's mills stood still, its administrations went back to the method
// without paper, which gives a fifth of the bureaucracy, and it got no taxes
// for three years. So, once every building has its methods:
//
//   - in a market that makes less than half the sulfur it uses, which is where
//     the game's shortages begin, paper mills start on pulp pressing: less paper
//     from the same wood, but no sulfur;
//   - a market whose buildings make a smaller part of the wood they use than
//     vanilla's do gets more logging camps, at most one for every paper mill, in
//     the states with the most forest and workers left. The rest is left to trade.

const (
	loggingCamp = "building_logging_camp"
	// shortageBelow: buildings make less when their market makes less than this
	// part of what it uses (GOODS_SHORTAGE_PENALTY_THRESHOLD)
	shortageBelow = 0.5
)

// startsOn lists the production methods a building starts on: those it was
// given, and the first one of every other group.
func (c *converter) startsOn(n *pdx.Node) []string {
	given := map[string]bool{}
	for _, p := range n.ListOf("activate_production_methods") {
		given[strings.Trim(p, "\"")] = true
	}
	t, _ := vanillaLevels(n)
	var out []string
	for _, g := range c.tech.BuildingPMGs[t] {
		pms := c.tech.PMGs[g]
		if len(pms) == 0 {
			continue
		}
		on := pms[0]
		for _, p := range pms {
			if given[p] {
				on = p
			}
		}
		out = append(out, on)
	}
	return out
}

// perLevel is how much of a good one level of a building makes and uses.
func (c *converter) perLevel(n *pdx.Node, good string) (made, used float64) {
	for _, pm := range c.startsOn(n) {
		if d := c.tech.PMs[pm]; d != nil {
			made += d.Out[good]
			used += d.In[good]
		}
	}
	return made, used
}

// goodsFlow is how much of a good the buildings of every market make and use.
func (c *converter) goodsFlow(good string, market func(string) string) (made, used map[string]float64) {
	made, used = map[string]float64{}, map[string]float64{}
	for _, owners := range c.w.Buildings {
		for o, bs := range owners {
			for _, b := range bs {
				_, lv := vanillaLevels(b.Node)
				m, u := c.perLevel(b.Node, good)
				made[market(o)] += m * float64(lv)
				used[market(o)] += u * float64(lv)
			}
		}
	}
	return made, used
}

// supplyMills gives the paper mills what they need.
func (c *converter) supplyMills() {
	over := c.overlords()
	// subjects are in the market of their overlord
	market := func(o string) string {
		for i := 0; over[o] != "" && i < 10; i++ {
			o = over[o]
		}
		return o
	}
	c.plainPaper(market)
	c.millWood(market)
}

// plainPaper puts paper mills back on their first method in markets that are
// short of a good only the better method uses, until the others can do.
func (c *converter) plainPaper(market func(string) string) {
	type flow struct{ made, used map[string]float64 }
	flows := map[string]flow{}
	back, why := map[string]int{}, map[string]string{}
	for _, st := range sortedKeys(c.w.Buildings) {
		for _, o := range sortedKeys(c.w.Buildings[st]) {
			for _, b := range c.w.Buildings[st][o] {
				t, lv := vanillaLevels(b.Node)
				if t != paperMill {
					continue
				}
				for i, pm := range c.startsOn(b.Node) {
					first, d := c.tech.PMs[c.firstMethod(t, i)], c.tech.PMs[pm]
					if d == nil || first == nil || d == first {
						continue
					}
					m := market(o)
					for _, good := range sortedKeys(d.In) {
						if first.In[good] > 0 {
							continue
						}
						f, ok := flows[good]
						if !ok {
							f.made, f.used = c.goodsFlow(good, market)
							flows[good] = f
						}
						if f.made[m] >= shortageBelow*f.used[m] {
							continue
						}
						if back[o] == 0 {
							why[o] = fmt.Sprintf("its market makes %.0f of the %.0f %s it would use", f.made[m], f.used[m], good)
						}
						dropMethod(b.Node, pm)
						back[o] += lv
						for g := range flows {
							flows[g].used[m] -= d.In[g] * float64(lv)
						}
						break
					}
				}
			}
		}
	}
	levels := 0
	var list []string
	for _, o := range sortedKeys(back) {
		levels += back[o]
		list = append(list, fmt.Sprintf("%s %d", o, back[o]))
		c.report("paper     %-4s %d paper mills start on the first method: %s", o, back[o], why[o])
	}
	if levels > 0 {
		c.logf("Paper mills: %d of them start on pulp pressing instead of sulfite pulping, because their market makes less than half the sulfur it uses: %s.", levels, strings.Join(list, ", "))
	}
}

// firstMethod is the first production method of the i-th group of a building
// that has any (the order of startsOn).
func (c *converter) firstMethod(t string, i int) string {
	for _, g := range c.tech.BuildingPMGs[t] {
		if pms := c.tech.PMGs[g]; len(pms) > 0 {
			if i == 0 {
				return pms[0]
			}
			i--
		}
	}
	return ""
}

// dropMethod takes a production method from a building, which then starts on
// the first one of that group.
func dropMethod(n *pdx.Node, pm string) {
	const methods = "activate_production_methods"
	list := n.Get(methods)
	if list == nil {
		return
	}
	var kept []*pdx.Node
	for _, m := range list.Children {
		if strings.Trim(m.Value, "\"") != pm {
			kept = append(kept, m)
		}
	}
	list.Children = kept
	if len(kept) > 0 {
		return
	}
	var rest []*pdx.Node
	for _, ch := range n.Children {
		if ch != list {
			rest = append(rest, ch)
		}
	}
	n.Children = rest
}

// millWood adds logging camps for the paper mills.
func (c *converter) millWood(market func(string) string) {
	vanillaMade, vanillaUsed := 0.0, 0.0
	for _, b := range c.g.Buildings {
		_, lv := vanillaLevels(b.Node)
		m, u := c.perLevel(b.Node, "wood")
		vanillaMade += m * float64(lv)
		vanillaUsed += u * float64(lv)
	}
	if vanillaMade <= 0 || vanillaUsed <= 0 {
		return
	}
	made, used := c.goodsFlow("wood", market)
	mills := map[string]map[string]int{} // market -> country -> paper mills
	for _, owners := range c.w.Buildings {
		for o, bs := range owners {
			for _, b := range bs {
				if t, lv := vanillaLevels(b.Node); t == paperMill {
					if mills[market(o)] == nil {
						mills[market(o)] = map[string]int{}
					}
					mills[market(o)][o] += lv
				}
			}
		}
	}
	total := 0
	added := map[string]int{}
	for _, m := range sortedKeys(mills) {
		lack := used[m]*vanillaMade/vanillaUsed - made[m]
		if lack <= 0 {
			continue
		}
		room, wood := map[subKey]int{}, map[subKey]float64{}
		for _, st := range sortedKeys(c.w.Regions) {
			for o := range mills[m] {
				k := subKey{st, o}
				if n, w := c.campRoom(k); n > 0 {
					room[k], wood[k] = n, w
				}
			}
		}
		placed, left := map[subKey]int{}, map[string]int{}
		for o, n := range mills[m] {
			left[o] = n
		}
		keys := sortedSubKeys(room)
		for {
			// the next camp goes where the most room is left for each camp it gets
			best, score := subKey{}, 0.0
			for _, k := range keys {
				if s := float64(room[k]) / float64(placed[k]+1); left[k.o] > 0 && placed[k] < room[k] && s > score {
					best, score = k, s
				}
			}
			if score == 0 || lack <= wood[best]/2 {
				break
			}
			placed[best]++
			left[best.o]--
			lack -= wood[best]
			made[m] += wood[best]
		}
		camps := map[string]int{}
		for _, k := range sortedSubKeys(placed) {
			c.addCamps(k, placed[k])
			camps[k.o] += placed[k]
		}
		for _, o := range sortedKeys(camps) {
			added[o] = camps[o]
			total += camps[o]
			c.report("wood      %-4s %d logging camps more for its %d paper mills: its market now makes %.0f of the %.0f wood its buildings use", o, camps[o], mills[m][o], made[m], used[m])
		}
	}
	if total == 0 {
		return
	}
	tags := sortedKeys(added)
	sort.SliceStable(tags, func(i, j int) bool { return added[tags[i]] > added[tags[j]] })
	var list []string
	for _, o := range tags[:min(len(tags), 12)] {
		list = append(list, fmt.Sprintf("%s %d", o, added[o]))
	}
	worldMade, worldUsed := 0.0, 0.0
	for _, m := range sortedKeys(used) {
		worldMade += made[m]
		worldUsed += used[m]
	}
	c.logf("Paper mills: %d countries get %d more logging camps for the wood of their mills (%s). The buildings of the world use %.2f times the wood they make (vanilla 1836: %.2f).",
		len(added), total, strings.Join(list, ", "), worldUsed/math.Max(1, worldMade), vanillaUsed/vanillaMade)
}

// campRoom is how many more logging camps a state part can take, for its forest
// and its workers, and the wood each would make. Camps that make hardwood
// instead of wood don't count.
func (c *converter) campRoom(k subKey) (int, float64) {
	reg, cc := c.w.Regions[k.st][k.o], c.w.Countries[k.o]
	res := c.stateRes(k.st)
	if reg == nil || cc == nil || cc.Type == "decentralized" || res.provinces == 0 || res.capped[loggingCamp] <= 0 {
		return 0, 0
	}
	if req := c.tech.BuildingReq[loggingCamp]; len(req) > 0 && !anyTech(c.techsOf(cc), req) {
		return 0, 0
	}
	first, _ := c.perLevel(c.econBuilding(loggingCamp, k.st, k.o, 1), "wood")
	wood := first
	forest := math.Floor(res.capped[loggingCamp] * float64(len(reg.Provinces)) / float64(res.provinces))
	workers := float64(reg.Total) * workingAdultRatio * maxEmployment
	for _, b := range c.w.Buildings[k.st][k.o] {
		t, lv := vanillaLevels(b.Node)
		if strings.HasPrefix(t, "building_subsistence") {
			continue
		}
		if t == loggingCamp {
			forest -= float64(lv)
			wood, _ = c.perLevel(b.Node, "wood")
		}
		workers -= float64(lv) * c.tech.BuildingJobs[t]
	}
	if wood < first || wood <= 0 {
		return 0, 0
	}
	return max(0, int(math.Min(forest, workers/c.jobsPerLevel(loggingCamp)))), wood
}

// addCamps gives a state part more logging camps, on the methods of those it has.
func (c *converter) addCamps(k subKey, levels int) {
	camps := c.econBuilding(loggingCamp, k.st, k.o, levels)
	for _, b := range c.w.Buildings[k.st][k.o] {
		if t, _ := vanillaLevels(b.Node); t == loggingCamp {
			joinBuilding(b.Node, camps)
			return
		}
	}
	if c.w.Buildings[k.st] == nil {
		c.w.Buildings[k.st] = map[string][]*buildingOut{}
	}
	c.w.Buildings[k.st][k.o] = append(c.w.Buildings[k.st][k.o], &buildingOut{camps})
}
