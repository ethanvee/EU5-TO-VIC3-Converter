package convert

import (
	"eu5tovic3/eu5"
	"eu5tovic3/mapping"
	"eu5tovic3/pdx"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// cultureRule is one link of data/official/culture_map.txt (ParadoxGameConverters
// EU5ToVic3). Any of the culture keys may match (culture, group, language or
// dialect); owner, religion and region each have to match when given.
type cultureRule struct {
	v3                                   string
	cultures, groups, languages, dialect map[string]bool
	religions, relGroups, owners         map[string]bool
	regions                              []string
}

type cultKey struct {
	cult, rel    int
	state, owner string
}

func set(v []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range v {
		m[x] = true
	}
	return m
}

func (c *converter) loadCultureRules() {
	links, err := mapping.LoadLinks(filepath.Join(c.opt.DataDir, "official", "culture_map.txt"))
	if err != nil {
		c.logf("No culture_map.txt; cultures are matched by geography only.")
		return
	}
	for _, l := range links {
		r := &cultureRule{v3: l.Get("vic3"), cultures: set(l.Vals["eu5"]), groups: set(l.Vals["eu5group"]),
			languages: set(l.Vals["eu5language"]), dialect: set(l.Vals["eu5dialect"]), religions: set(l.Vals["eu5religion"]),
			relGroups: set(l.Vals["eu5religiongroup"]), owners: set(l.Vals["owner"]), regions: l.Vals["region"]}
		if _, ok := c.g.Cultures[r.v3]; ok {
			c.cultRules = append(c.cultRules, r)
		}
	}
	c.cultCache = map[cultKey]string{}
}

func (c *converter) cultName(id int) string {
	if cu := c.s.Cultures[id]; cu != nil {
		return cu.Name
	}
	return ""
}

// ownName is the key of the name a culture goes by: its definition's, or for a
// culture group unified in EU5 the group's ("Chinese", with the definition
// Sino-Viet-Sino-Arabian). If both are called the same they stay one culture.
func (c *converter) ownName(id int) string {
	name := c.cultName(id)
	if cu := c.s.Cultures[id]; cu != nil && cu.Group != "" {
		if d := c.w.Names[cu.Group]; d == "" || d != c.w.Names[name] {
			return cu.Group
		}
	}
	return name
}

func (c *converter) relName(id int) string {
	if r := c.s.Religions[id]; r != nil {
		return r.Name
	}
	return ""
}

// ruleMatch returns the V3 culture of the first rule that fits.
func (c *converter) ruleMatch(cult, rel, state, owner string) string {
	def := c.opt.Defs.Cultures[cult]
	relGroup := ""
	if rd := c.opt.Defs.Religions[rel]; rd != nil {
		relGroup = rd.Group
	}
	for _, r := range c.cultRules {
		fits := r.cultures[cult]
		if !fits && def != nil {
			for _, g := range def.Groups {
				if r.groups[g] {
					fits = true
					break
				}
			}
			fits = fits || r.languages[def.Language] || r.dialect[def.Dialect]
		}
		if !fits {
			continue
		}
		if len(r.owners) > 0 && !r.owners[owner] {
			continue
		}
		if len(r.religions) > 0 || len(r.relGroups) > 0 {
			if rel == "" || !(r.religions[rel] || r.relGroups[relGroup]) {
				continue
			}
		}
		if len(r.regions) > 0 {
			if state == "" {
				continue
			}
			ok := false
			for _, reg := range r.regions {
				if c.g.InRegion(state, reg) {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		return r.v3
	}
	return ""
}

// culture maps an EU5 culture without context (for a country's cultures).
func (c *converter) culture(id int) string {
	if id < 0 {
		return ""
	}
	if v, ok := c.w.CultureMap[id]; ok {
		return v
	}
	name := c.cultName(id)
	v, how := "", ""
	if _, ok := c.g.Cultures[name]; ok && name != "" {
		v, how = name, "same name"
	} else if v = c.ruleMatch(name, "", "", ""); v != "" {
		v, how = c.ck3Culture(id, v, "culture_map")
	} else if v = c.geoCulture[id]; v != "" {
		how = "geography"
	}
	c.cultureBase[id] = v
	if c.oneToOneCultures() {
		if k := c.ownCulture(id, v); k != "" {
			v = k
			if k != c.cultureBase[id] {
				how = "own culture, traits of " + c.cultureBase[id]
			}
		}
	}
	c.w.CultureMap[id] = v
	c.cultureHow[id] = how
	return v
}

func (c *converter) oneToOneCultures() bool { return !strings.EqualFold(c.opt.Cultures, "vanilla") }

// ownCulture gives an EU5 culture its own Victoria 3 culture: the vanilla one
// of the same key, or a new culture "eu5_<key>" with the EU5 name, colour and
// main religion, and the traits, names and graphics of the vanilla culture it
// matches (base; by geography when no rule matches). A culture group unified in
// EU5 is a culture of its own, with the traits of the culture that unified it.
func (c *converter) ownCulture(id int, base string) string {
	name := c.ownName(id)
	if name == "" {
		return ""
	}
	display := c.w.Names[name]
	if _, ok := c.g.Cultures[name]; ok {
		if display != "" {
			c.w.CultureNames[name] = display
		}
		return name
	}
	key := "eu5_" + name
	if nc := c.newCulture[key]; nc != nil {
		return key
	}
	if base == "" {
		base = c.geoCulture[id]
	}
	if c.g.CultureNodes[base] == nil {
		return ""
	}
	if display == "" {
		display = prettify(strings.TrimSuffix(name, "_group"))
	}
	rel := c.g.Cultures[base]
	best := 0.0
	for r, v := range c.cultRelPeople[id] {
		if m := c.religion(r); m != "" && (v > best || (v == best && m < rel)) {
			best, rel = v, m
		}
	}
	col := [3]int{}
	if cu := c.s.Cultures[id]; cu != nil {
		col = cu.Color
	}
	if col == [3]int{} {
		col = colorOfNode(c.g.CultureNodes[base])
	}
	nc := &NewCulture{Key: key, Name: display, Base: base, Religion: rel, Color: col, EU5: c.cultName(id)}
	c.newCulture[key] = nc
	c.w.NewCultures = append(c.w.NewCultures, nc)
	c.g.Cultures[key] = rel
	c.g.CultureHeritage[key] = c.g.CultureHeritage[base]
	return key
}

func colorOfNode(n *pdx.Node) [3]int {
	var out [3]int
	v := n.Get("color").Values()
	if len(v) >= 3 {
		for i := 0; i < 3; i++ {
			f, _ := strconv.ParseFloat(v[len(v)-3+i], 64)
			if f <= 1 && f > 0 {
				f *= 255
			}
			out[i] = int(f)
		}
	}
	return out
}

// cultureAt maps the culture of people of an EU5 culture and religion living in
// a V3 state owned by owner. Regional rules (colonial cultures and so on) apply here.
func (c *converter) cultureAt(cult, rel int, state, owner string) string {
	k := cultKey{cult, rel, state, owner}
	if v, ok := c.cultCache[k]; ok {
		return v
	}
	if c.oneToOneCultures() {
		// one to one: the EU5 culture is its own culture everywhere
		if v := c.culture(cult); v != "" {
			c.cultCache[k] = v
			return v
		}
	}
	name := c.cultName(cult)
	v := c.ruleMatch(name, c.relName(rel), state, owner)
	if v == "" {
		v = c.culture(cult)
	}
	if v == "" {
		v = argmax(c.vanillaStateCult[state])
	}
	c.cultCache[k] = v
	return v
}

// religion maps an EU5 religion id to a V3 religion (existing or created).
func (c *converter) religion(id int) string {
	if v, ok := c.w.ReligionMap[id]; ok {
		return v
	}
	return ""
}

// mapIdentities prepares culture and religion matching for every EU5 culture and religion in the save.
func (c *converter) mapIdentities() error {
	if c.opt.Defs == nil {
		c.opt.Defs = &eu5.Defs{Cultures: map[string]*eu5.CultureDef{}, Religions: map[string]*eu5.ReligionDef{}}
	}
	c.w.CultureMap = map[int]string{}
	c.w.ReligionMap = map[int]string{}
	c.w.CultureNames = map[string]string{}
	c.cultureHow = map[int]string{}
	c.cultureBase = map[int]string{}
	c.newCulture = map[string]*NewCulture{}
	c.cultRelPeople = map[int]map[int]float64{}
	for _, m := range c.provPops {
		for k, v := range m {
			if c.cultRelPeople[k[0]] == nil {
				c.cultRelPeople[k[0]] = map[int]float64{}
			}
			c.cultRelPeople[k[0]][k[1]] += v
		}
	}
	c.loadCultureRules()
	c.prepareGeoCultures()
	c.mapReligions()
	// report cultures by population
	people := map[int]float64{}
	for _, m := range c.provPops {
		for k, v := range m {
			people[k[0]] += v
		}
	}
	ids := make([]int, 0, len(people))
	for id := range people {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return people[ids[i]] > people[ids[j]] })
	how := map[string]int{}
	for _, id := range ids {
		v := c.culture(id)
		how[c.cultureHow[id]]++
		c.report("culture  %-28s -> %-22s (%s, %.0f people)", c.ownName(id), v, c.cultureHow[id], people[id])
	}
	c.logUnified(ids, people)
	if c.oneToOneCultures() {
		c.logf("Cultures one to one: %d EU5 cultures, %d of them new Victoria 3 cultures with their EU5 name, colour and religion (traits, names and graphics from the closest vanilla culture).", len(ids), len(c.w.NewCultures))
	} else {
		c.logf("Mapped %d EU5 cultures (%s); regional rules can still change them per state.", len(ids), formatCounts(how))
	}
	return nil
}

// logUnified names the culture groups unified in EU5 and what became of them.
func (c *converter) logUnified(ids []int, people map[int]float64) {
	var s []string
	for _, id := range ids {
		if cu := c.s.Cultures[id]; cu != nil && cu.Group != "" {
			name := c.w.Names[cu.Group]
			if name == "" {
				name = cu.Group
			}
			size := fmt.Sprintf("%.1f million", people[id]/1e6)
			if people[id] < 1e6 {
				size = fmt.Sprintf("%.0f thousand", people[id]/1e3)
			}
			s = append(s, fmt.Sprintf("%s (%s, %s people)", name, c.w.CultureMap[id], size))
		}
	}
	if len(s) > 0 {
		c.logf("Culture groups unified in EU5: %s.", strings.Join(s, ", "))
	}
}

func formatCounts(m map[string]int) string {
	var parts []string
	for _, k := range sortedKeys(m) {
		name := k
		if name == "" {
			name = "unmatched"
		}
		parts = append(parts, fmt.Sprintf("%s: %d", name, m[k]))
	}
	return strings.Join(parts, ", ")
}

// prepareGeoCultures: for each EU5 culture, the V3 culture vanilla Victoria 3
// places where most of its people live (settler and diaspora cultures count less).
func (c *converter) prepareGeoCultures() {
	byState := map[int]map[string]float64{}
	for prov, m := range c.provPops {
		st := c.g.ProvinceState[prov]
		for k, v := range m {
			if byState[k[0]] == nil {
				byState[k[0]] = map[string]float64{}
			}
			byState[k[0]][st] += v
		}
	}
	c.geoCulture = map[int]string{}
	c.geoScore = map[int]map[string]float64{}
	for id, states := range byState {
		score := map[string]float64{}
		for st, v := range states {
			tot := c.vanillaStateTotal[st]
			if tot <= 0 {
				continue
			}
			for cu, n := range c.vanillaStateCult[st] {
				score[cu] += v * n / tot
			}
		}
		if len(score) == 0 {
			// nobody in vanilla there: nearest states with people
			for st := range states {
				for _, near := range c.nearestStates(st, 3) {
					for cu, n := range c.vanillaStateCult[near] {
						score[cu] += n
					}
				}
			}
		}
		c.geoCulture[id], c.geoScore[id] = argmax(score), score
	}
}

// nearestStates returns up to n states closest to st that have vanilla people.
func (c *converter) nearestStates(st string, n int) []string {
	p, ok := c.statePos[st]
	if !ok {
		return nil
	}
	type sd struct {
		s string
		d float64
	}
	var all []sd
	for s, q := range c.statePos {
		if s != st && c.vanillaStateTotal[s] > 0 {
			dx := math.Abs(p[0] - q[0])
			dx = math.Min(dx, 8192-dx)
			all = append(all, sd{s, math.Hypot(dx, p[1]-q[1])})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].d < all[j].d })
	var out []string
	for i := 0; i < n && i < len(all); i++ {
		out = append(out, all[i].s)
	}
	return out
}

// mapReligions: religion_map.txt first, then the same name, then a new Victoria 3
// religion for EU5 religions with real followers (with heritage, icon and taboos
// from religion_group_map.txt), else the main V3 religion of that heritage.
func (c *converter) mapReligions() {
	links, _ := mapping.LoadLinks(filepath.Join(c.opt.DataDir, "official", "religion_map.txt"))
	direct := map[string]string{}
	for _, l := range links {
		if v := l.Get("vic3"); c.g.Religions[v] != nil {
			for _, e := range l.Vals["eu5"] {
				if _, seen := direct[e]; !seen {
					direct[e] = v
				}
			}
		}
	}
	type groupInfo struct {
		heritage, icon string
		taboos         []string
	}
	groups := map[string]*groupInfo{}
	glinks, _ := mapping.LoadLinks(filepath.Join(c.opt.DataDir, "official", "religion_group_map.txt"))
	for _, l := range glinks {
		gi := &groupInfo{heritage: l.Get("vic3"), icon: l.Get("icon"), taboos: l.Vals["taboo"]}
		for _, e := range l.Vals["eu5"] {
			if groups[e] == nil {
				groups[e] = gi
			}
		}
	}
	// the most widespread vanilla religion of each heritage, as last resort
	heritageMain := map[string]string{}
	{
		w := map[string]map[string]float64{}
		for _, p := range c.g.VanillaPops {
			rel := p.Religion
			if rel == "" {
				rel = c.g.Cultures[p.Culture]
			}
			h := c.tech.ReligionHeritage[rel]
			if w[h] == nil {
				w[h] = map[string]float64{}
			}
			w[h][rel] += p.Size
		}
		for h, m := range w {
			heritageMain[h] = argmax(m)
		}
	}
	people := map[int]float64{}
	for _, m := range c.provPops {
		for k, v := range m {
			people[k[1]] += v
		}
	}
	for _, r := range c.s.Religions {
		if _, ok := people[r.ID]; !ok {
			people[r.ID] = 0
		}
	}
	ids := make([]int, 0, len(people))
	for id := range people {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if people[ids[i]] != people[ids[j]] {
			return people[ids[i]] > people[ids[j]]
		}
		return ids[i] < ids[j]
	})
	created := 0
	for _, id := range ids {
		name := c.relName(id)
		if name == "" {
			continue
		}
		v, how := "", ""
		group := ""
		if rd := c.opt.Defs.Religions[name]; rd != nil {
			group = rd.Group
		} else if r := c.s.Religions[id]; r != nil {
			group = r.Group
		}
		gi := groups[group]
		switch {
		case direct[name] != "":
			v, how = direct[name], "religion_map"
		case c.g.Religions[name] != nil:
			v, how = name, "same name"
		case gi != nil && people[id] >= 20000:
			key := "eu5_" + name
			taboos := gi.taboos
			if t := c.opt.Taboos; t != nil {
				// TabooSource eu5 / ck3: EU5 goods rules, tables and the CK3 save
				taboos = safeTaboos(append(append([]string{}, gi.taboos...), t.Goods[name]...))
				if t.Unclothed[name] && !c.opt.Unclothed[name] {
					c.w.UnclothedReligions = append(c.w.UnclothedReligions, key)
				}
			}
			if c.opt.Unclothed[name] {
				c.w.UnclothedReligions = append(c.w.UnclothedReligions, key)
			}
			nr := &NewReligion{Key: key, Name: c.religionName(name), Heritage: gi.heritage, Taboos: taboos,
				Icon: c.religionIcon(gi.icon, gi.heritage), Color: c.religionColor(name)}
			c.w.NewReligions = append(c.w.NewReligions, nr)
			v, how = key, "new religion ("+gi.heritage+")"
			if len(taboos) > len(gi.taboos) {
				how += ", taboos " + strings.Join(taboos, " ")
			}
			created++
		case gi != nil && heritageMain[gi.heritage] != "":
			v, how = heritageMain[gi.heritage], "heritage "+gi.heritage
		default:
			v, how = "animist", "fallback"
			if c.g.Religions[v] == nil {
				v = "catholic"
			}
		}
		c.w.ReligionMap[id] = v
		c.report("religion %-28s -> %-22s (%s, %.0f people)", name, v, how, people[id])
	}
	c.logf("Mapped %d EU5 religions; created %d new Victoria 3 religions for EU5 faiths without a match.", len(ids), created)
}

func (c *converter) religionName(key string) string {
	if v := c.w.Names[key]; v != "" {
		return v
	}
	return prettify(key)
}

func (c *converter) religionColor(key string) [3]float64 {
	if rd := c.opt.Defs.Religions[key]; rd != nil && rd.Color != [3]int{} {
		return [3]float64{float64(rd.Color[0]) / 255, float64(rd.Color[1]) / 255, float64(rd.Color[2]) / 255}
	}
	h := hashColor(key)
	return [3]float64{float64(h[0]) / 255, float64(h[1]) / 255, float64(h[2]) / 255}
}

// religionIcon returns the icon of the vanilla Victoria 3 religion named in
// religion_group_map.txt (e.g. "oriental_orthodox" uses coptic.dds), else the
// icon of a vanilla religion with the same heritage, else animist.
func (c *converter) religionIcon(religion, heritage string) string {
	if n := c.g.Religions[religion]; n != nil {
		if ic := n.Str("icon", ""); ic != "" {
			return ic
		}
	}
	keys := make([]string, 0, len(c.g.Religions))
	for k := range c.g.Religions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if n := c.g.Religions[k]; n != nil && n.Str("heritage", "") == heritage {
			if ic := n.Str("icon", ""); ic != "" {
				return ic
			}
		}
	}
	return "gfx/interface/icons/religion_icons/animist.dds"
}
