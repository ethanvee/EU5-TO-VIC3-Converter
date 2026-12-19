package convert

import (
	"math"
	"sort"
	"strings"
)

// ArmySize = eu5 (the default; regiments is V1.24): how big each army is.
//
// V1.24 counts every EU5 regiment once, however full it is, and makes the
// levies raised at the time of the save conscripts. EU5 standing armies are
// small and uneven in peace (in the 1388 save China has none) and levies only
// exist while a war is on, so in eu5 mode:
//   - regulars: a country fields the men in its regular regiments
//     (mercenaries at half), or what EU5 expects it to field
//     (expected_army_size) when that is more; with neither, a quarter of its
//     manpower. The world gets vanilla 1836's battalions times its people
//     against vanilla's (as the economy), so this sets each country's share. Within a country the battalions follow
//     its regiments' states and kinds (infantry at the capital without any);
//   - conscripts: the most levies the country can raise in each EU5 province
//     (army_levies), at the same men per battalion as the regulars, in the
//     state of the province. The army law caps conscripts per state as before
//     (peasant levies allow many, a professional army few); what doesn't fit
//     moves to the nearest state.

// levyCategory is the EU5 unit category conscripts are made from.
const levyCategory = "army_heavy_infantry"

// sizeArmies returns the battalions of every country, by state, unit
// category and levy, for ArmySize = eu5.
func (c *converter) sizeArmies(umap map[string]unitLink, vanBat int) map[string]map[unitKey]int {
	owns := map[string]bool{}
	for _, owners := range c.w.Regions {
		for o := range owners {
			owns[o] = true
		}
	}
	ok := func(tag string) bool {
		cc := c.w.Countries[tag]
		return cc != nil && cc.Type != "decentralized" && owns[tag]
	}
	regular := map[string]map[unitKey]float64{} // thousands of men by state and category
	men := map[string]float64{}
	homes := map[int]string{}
	for _, u := range c.s.Subunits {
		cat := c.opt.Defs.UnitCategory[u.Type]
		if _, has := umap[cat]; !has || strings.HasPrefix(cat, "navy_") || u.Levy {
			continue
		}
		tag := c.eu5ToTag[u.Owner]
		if !ok(tag) {
			continue
		}
		m := u.Strength
		if m <= 0 {
			m = 0.5
		}
		if u.Mercenary {
			m /= 2
		}
		st, seen := homes[u.Home]
		if !seen {
			st = c.homeState(u.Home)
			homes[u.Home] = st
		}
		if regular[tag] == nil {
			regular[tag] = map[unitKey]float64{}
		}
		regular[tag][unitKey{st, cat, false}] += m
		men[tag] += m
	}
	expected, manpower := map[string]float64{}, map[string]float64{}
	for _, id := range sortedInts(c.s.Countries) {
		if tag, ec := c.eu5ToTag[id], c.s.Countries[id]; ok(tag) {
			expected[tag] += ec.ExpectedArmy
			manpower[tag] += ec.MaxManpower
		}
	}
	weight := map[string]float64{}
	total := 0.0
	for _, tag := range sortedKeys(c.w.Countries) {
		if !ok(tag) {
			continue
		}
		w := math.Max(men[tag], expected[tag])
		if w == 0 {
			w = 0.25 * manpower[tag]
		}
		if w > 0 {
			weight[tag] = w
			total += w
		}
	}
	out := map[string]map[unitKey]int{}
	if total == 0 {
		return out
	}
	// vanilla 1836's battalions for vanilla 1836's people
	van, conv := 0.0, 0.0
	for _, st := range sortedKeys(c.vanillaStateTotal) {
		van += c.vanillaStateTotal[st]
	}
	for _, owners := range c.w.Regions {
		for _, r := range owners {
			conv += float64(r.Total)
		}
	}
	people := 1.0
	if van > 0 && conv > 0 {
		people = conv / van
	}
	perMen := float64(vanBat) * people / total // battalions per thousand men
	want := map[string]map[unitKey]float64{}
	add := func(tag string, k unitKey, v float64) {
		if want[tag] == nil {
			want[tag] = map[unitKey]float64{}
		}
		want[tag][k] += v
	}
	for tag, w := range weight {
		n := w * perMen
		if men[tag] > 0 {
			for k, m := range regular[tag] {
				add(tag, k, n*m/men[tag])
			}
		} else {
			add(tag, unitKey{c.w.Countries[tag].Capital, levyCategory, false}, n)
		}
	}
	// conscripts from the levies each province can raise, placed in the state
	// of the province's first location (lowest id) that has one; maps are
	// walked in a fixed order so that every run gives the same armies
	provState := map[int64]string{}
	for _, id := range sortedInts(c.s.Locations) {
		if l := c.s.Locations[id]; l.Province != 0 && provState[l.Province] == "" {
			provState[l.Province] = c.homeState(l.ID)
		}
	}
	levies := 0.0
	for _, p := range sortedInts(c.s.ProvinceLevies) {
		byCountry := c.s.ProvinceLevies[p]
		for _, id := range sortedInts(byCountry) {
			m := byCountry[id]
			tag := c.eu5ToTag[id]
			if !ok(tag) || provState[p] == "" {
				continue
			}
			add(tag, unitKey{provState[p], levyCategory, true}, m*perMen)
			levies += m
		}
	}
	regulars, conscripts := 0, 0
	for tag, ks := range want {
		order := make([]unitKey, 0, len(ks))
		for k := range ks {
			order = append(order, k)
		}
		sort.Slice(order, func(i, j int) bool {
			a, b := order[i], order[j]
			if a.State != b.State {
				return a.State < b.State
			}
			if a.Category != b.Category {
				return a.Category < b.Category
			}
			return !a.Levy && b.Levy
		})
		out[tag] = roundShares(ks, order)
		for k, n := range out[tag] {
			if k.Levy {
				conscripts += n
			} else {
				regulars += n
			}
		}
	}
	c.logf("Armies (ArmySize = eu5): %d countries field %.0fk men (regiments, expected army size or manpower) and can raise %.0fk levies. Vanilla 1836 has %d battalions; with x%.2f its people, %.2f battalions per 1000 men: %d regular and %d conscript battalions before the army laws' caps.",
		len(weight), total, levies, vanBat, people, perMen, regulars, conscripts)
	return out
}

// roundShares rounds v to whole numbers that add up to its rounded total
// (largest remainders first); order lists every key of v.
func roundShares[K comparable](v map[K]float64, order []K) map[K]int {
	sum := 0.0
	for _, k := range order {
		sum += v[k]
	}
	left := int(math.Round(sum))
	out := map[K]int{}
	type rem struct {
		r float64
		k K
	}
	var rems []rem
	for _, k := range order {
		whole := int(math.Floor(v[k]))
		if whole > 0 {
			out[k] = whole
		}
		left -= whole
		rems = append(rems, rem{v[k] - float64(whole), k})
	}
	sort.SliceStable(rems, func(i, j int) bool { return rems[i].r > rems[j].r })
	for _, r := range rems {
		if left <= 0 {
			break
		}
		out[r.k]++
		left--
	}
	return out
}

// sortedInts returns the keys of m in increasing order.
func sortedInts[K int | int64, V any](m map[K]V) []K {
	out := make([]K, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
