package convert

import (
	"eu5tovic3/eu5"
	"eu5tovic3/mapping"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// countryCultures returns the mapped V3 cultures of an EU5 country (primary first).
func (c *converter) countryCultures(ec *eu5.Country) []string {
	var out []string
	add := func(s string) {
		if s == "" {
			return
		}
		for _, x := range out {
			if x == s {
				return
			}
		}
		out = append(out, s)
	}
	add(c.culture(ec.PrimaryCulture))
	for _, a := range ec.Accepted {
		if len(out) >= 4 {
			break
		}
		add(c.culture(a))
	}
	return out
}

func (c *converter) ownedProvsByID() map[int64][]string {
	m := map[int64][]string{}
	for _, prov := range sortedKeys(c.provOwnerID) {
		if o := c.provOwnerID[prov]; o != eu5.Unowned {
			m[o] = append(m[o], prov)
		}
	}
	return m
}

func (c *converter) assignTags() {
	// data/official/country_mappings.txt (ParadoxGameConverters EU5ToVic3): by EU5 tag or English name, first rule wins
	type crule struct{ tag, name, v3 string }
	var rules []crule
	if links, err := mapping.LoadLinks(filepath.Join(c.opt.DataDir, "official", "country_mappings.txt")); err == nil {
		for _, l := range links {
			if l.Get("flag") != "" || l.Get("reform") != "" {
				continue // rules locked to EU5 flags or reforms are not supported
			}
			rules = append(rules, crule{l.Get("eu5"), l.Get("name"), l.Get("vic3")})
		}
	}
	tableTag := func(ec *eu5.Country) string {
		name := c.countryName(ec)
		for _, r := range rules {
			if (r.tag != "" && r.tag == ec.Tag) || (r.name != "" && strings.EqualFold(r.name, name)) {
				return r.v3
			}
		}
		return ""
	}
	c.eu5ToTag = map[int64]string{}
	owned := c.ownedProvsByID()
	ids := c.s.SortedCountryIDs()
	var alive []int64
	for _, id := range ids {
		if len(owned[id]) > 0 {
			alive = append(alive, id)
		}
	}
	dropped := len(c.s.Countries) - len(alive)
	if dropped > 0 {
		c.logf("%d EU5 countries are not converted: none of their land lies on Victoria 3 land (only lakes, wasteland or map edges).", dropped)
	}
	// capital state each EU5 country holds most of
	ownsState := func(id int64, st string) bool {
		n, tot := 0, 0
		for _, p := range c.g.States[st].Provinces {
			tot++
			if c.provOwnerID[p] == id {
				n++
			}
		}
		return tot > 0 && 2*n >= tot
	}
	hasCult := func(def []string, cults []string) bool {
		for _, a := range def {
			for _, b := range cults {
				if a == b {
					return true
				}
			}
		}
		return false
	}
	use := func(id int64, tag, how string) {
		c.eu5ToTag[id] = tag
		c.taken[tag] = true
		ec := c.s.Countries[id]
		c.report("country %-8s (%s) -> %s (%s)", ec.Tag, c.countryName(ec), tag, how)
	}
	// a nation such as Italy stays free for whoever unites it, unless the
	// country holds a good part of it (historical.go)
	c.leftTag = map[int64]string{}
	leave := func(id int64, tag string) bool {
		if c.adaptEvents() && slices.Contains(eventTags, tag) {
			return true
		}
		if !c.keepsNationFree(tag, func(st string) bool { return ownsState(id, st) }) {
			return false
		}
		if c.leftTag[id] == "" {
			c.leftTag[id] = tag
		}
		ec := c.s.Countries[id]
		c.report("country %-8s (%s) doesn't get the tag %s: it holds too little of that nation, which can now be formed", ec.Tag, c.countryName(ec), tag)
		return true
	}
	// pass 1: explicit table and identical tags with matching culture
	for _, id := range alive {
		ec := c.s.Countries[id]
		if t := tableTag(ec); t != "" && c.g.Countries[t] != nil && !c.taken[t] && !leave(id, t) {
			use(id, t, "country_mappings")
			continue
		}
		if def := c.g.Countries[ec.Tag]; def != nil && !c.taken[ec.Tag] && def.Type != "decentralized" && hasCult(def.Cultures, c.countryCultures(ec)) && !leave(id, ec.Tag) {
			use(id, ec.Tag, "same tag and culture")
		}
	}
	// pass 2: geographic - holds the V3 country's capital and shares its culture.
	// Prefer the V3 country whose capital is the EU5 capital, then the biggest
	// vanilla country; tags that are not on the vanilla map (formables,
	// releasables) are only used for an exact capital match.
	vanillaPop := map[string]float64{}
	for _, p := range c.g.VanillaPops {
		vanillaPop[p.Owner] += p.Size
	}
	for _, id := range alive {
		if c.eu5ToTag[id] != "" {
			continue
		}
		ec := c.s.Countries[id]
		cults := c.countryCultures(ec)
		capState := ""
		if l := c.s.Locations[ec.Capital]; l != nil {
			best := 0.0
			for _, pw := range c.locW[l.Name] {
				if pw.W > best {
					best, capState = pw.W, c.g.ProvinceState[pw.Prov]
				}
			}
		}
		bestTag, bestScore := "", 0.0
		for _, tag := range sortedKeys(c.g.Countries) {
			def := c.g.Countries[tag]
			if c.taken[tag] || def.Type == "decentralized" {
				continue
			}
			capital := def.Node.Str("capital", "")
			if c.g.States[capital] == nil || !ownsState(id, capital) || !hasCult(def.Cultures, cults) || leave(id, tag) {
				continue
			}
			score := vanillaPop[tag]
			if capital == capState {
				score += 1e12
			} else if score == 0 {
				continue
			}
			if score > bestScore {
				bestTag, bestScore = tag, score
			}
		}
		if bestTag != "" {
			use(id, bestTag, "holds the capital of "+bestTag+" with matching culture")
		}
	}
	// pass 3: new tags
	for _, id := range alive {
		if c.eu5ToTag[id] != "" {
			continue
		}
		use(id, c.newTag(), "new tag")
	}
}

// recognizedTag says whether the game recognizes the country of a tag from the
// start. A country that left its tag to a nation (leftTag) is still as
// recognized as on that tag.
func (c *converter) recognizedTag(tag string, id int64) bool {
	def := c.g.Countries[tag]
	if def == nil {
		def = c.g.Countries[c.leftTag[id]]
	}
	return def != nil && def.Type == "recognized"
}

var tagSeq = 0

func (c *converter) newTag() string {
	const al = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for {
		n := tagSeq
		tagSeq++
		// Z00..ZZZ, then Y00..
		first := "ZYXWV"[n/1296%5]
		tag := fmt.Sprintf("%c%c%c", first, al[n/36%36], al[n%36])
		if c.g.Countries[tag] == nil && !c.taken[tag] {
			c.taken[tag] = true
			return tag
		}
	}
}

// fillUnowned gives every unowned V3 province an owner.
func (c *converter) fillUnowned() {
	// 1. empty land (no EU5 owner and no people) goes to the nearest owner,
	//    found by spreading out over neighbouring provinces. This splits deserts
	//    and wastelands naturally between the countries around them.
	empty := func(p string) bool { return c.provOwnerID[p] == eu5.Unowned && c.provPeople(p) < 1 }
	// UnownedLand = neighbours: populated unowned land (tribes EU5 leaves
	// without an owner) is also taken by the nearest owner, when that owner
	// already holds land in the same state and rules from the same continent.
	takes := func(o int64, q string) bool { return false }
	tribal := 0
	if c.opt.UnownedLand == "neighbours" {
		takes = c.tribalTaker()
	}
	if len(c.adj) > 0 {
		var queue []string
		for _, p := range sortedKeys(c.provOwnerID) {
			if c.provOwnerID[p] != eu5.Unowned {
				queue = append(queue, p)
			}
		}
		for len(queue) > 0 {
			p := queue[0]
			queue = queue[1:]
			o := c.provOwnerID[p]
			for _, q := range c.adj[p] {
				if _, land := c.g.ProvinceState[q]; !land || c.provOwnerID[q] != eu5.Unowned {
					continue
				}
				if empty(q) {
					c.provOwnerID[q] = o
					queue = append(queue, q)
				} else if takes(o, q) {
					c.provOwnerID[q] = o
					queue = append(queue, q)
					tribal++
				}
			}
		}
	}
	if c.opt.UnownedLand == "neighbours" {
		c.logf("Unowned land (neighbours): %d populated unowned provinces joined the neighbouring EU5 owner.", tribal)
	}
	// 2. per state: leftover empty land joins the state's main owner, and
	//    populated but unowned land (tribes inside a country) joins it when that
	//    owner holds at least half of the state.
	for _, st := range c.g.StateOrder {
		count := map[int64]int{}
		for _, p := range c.g.States[st].Provinces {
			if o := c.provOwnerID[p]; o != eu5.Unowned {
				count[o]++
			}
		}
		if len(count) == 0 {
			continue
		}
		var maj int64
		best := -1
		for o, n := range count {
			if n > best || (n == best && o < maj) {
				maj, best = o, n
			}
		}
		majority := 2*best >= len(c.g.States[st].Provinces)
		for _, p := range c.g.States[st].Provinces {
			if c.provOwnerID[p] == eu5.Unowned && (majority || c.provPeople(p) < 1) {
				c.provOwnerID[p] = maj
			}
		}
	}
	for prov, id := range c.provOwnerID {
		if id != eu5.Unowned {
			c.w.ProvOwner[prov] = c.eu5ToTag[id]
		}
	}
	// 3. remaining: vanilla decentralized owner, or a generated native nation.
	//    Neighbouring states of the same native culture share one nation, which
	//    keeps the number of countries (and the game's workload) down.
	kept := map[string]bool{}
	nativeStates := []string{}
	nativeCulture := map[string]string{}
	for _, st := range c.g.StateOrder {
		need := false
		for _, p := range c.g.States[st].Provinces {
			if c.w.ProvOwner[p] != "" {
				continue
			}
			vo := c.g.VanillaOwner[p]
			if def := c.g.Countries[vo]; def != nil && def.Type == "decentralized" && (!c.taken[vo] || kept[vo]) {
				c.w.ProvOwner[p] = vo
				c.taken[vo] = true
				kept[vo] = true
				continue
			}
			need = true
		}
		if need {
			nativeStates = append(nativeStates, st)
			w := map[string]float64{}
			for _, p := range c.g.States[st].Provinces {
				if c.w.ProvOwner[p] == "" {
					for k, v := range c.provPops[p] {
						if cu := c.culture(k[0]); cu != "" {
							w[cu] += v
						}
					}
				}
			}
			if len(w) == 0 {
				w = c.vanillaStateCult[st]
			}
			cu := argmax(w)
			if cu == "" {
				cu = "british"
			}
			nativeCulture[st] = cu
		}
	}
	// union neighbouring native states with the same culture
	parent := map[string]string{}
	var find func(string) string
	find = func(x string) string {
		if parent[x] == "" || parent[x] == x {
			return x
		}
		r := find(parent[x])
		parent[x] = r
		return r
	}
	isNative := map[string]bool{}
	for _, st := range nativeStates {
		isNative[st] = true
	}
	for _, st := range nativeStates {
		for _, p := range c.g.States[st].Provinces {
			for _, q := range c.adj[p] {
				st2 := c.g.ProvinceState[q]
				if c.opt.MergeNatives && st2 != "" && st2 != st && isNative[st2] && nativeCulture[st2] == nativeCulture[st] {
					a, b := find(st), find(st2)
					if a != b {
						if a < b {
							parent[b] = a
						} else {
							parent[a] = b
						}
					}
				}
			}
		}
	}
	natives := map[string]string{} // root state -> tag
	nativeOf := map[string]string{}
	for _, st := range nativeStates {
		root := find(st)
		if natives[root] == "" {
			natives[root] = c.newTag()
		}
		nativeOf[st] = natives[root]
		for _, p := range c.g.States[st].Provinces {
			if c.w.ProvOwner[p] == "" {
				c.w.ProvOwner[p] = natives[root]
			}
		}
	}
	for tag := range kept {
		def := c.g.Countries[tag]
		c.w.Countries[tag] = &Country{Tag: tag, Kind: "vanilla", Type: "decentralized", Cultures: def.Cultures,
			Tier: def.Node.Str("tier", "principality"), Reused: true}
	}
	for root, tag := range natives {
		cul := nativeCulture[root]
		c.w.Countries[tag] = &Country{Tag: tag, Kind: "native", Type: "decentralized", Cultures: []string{cul},
			Tier: "principality", Name: prettify(strings.TrimPrefix(root, "STATE_")) + " Tribes", Adj: prettify(cul),
			Color: hashColor(root)}
	}
	c.logf("Unowned EU5 land: kept %d vanilla decentralized nations and created %d native nations.", len(kept), len(natives))
}

func hashColor(s string) [3]int {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return [3]int{int(60 + h%140), int(60 + (h>>8)%140), int(60 + (h>>16)%140)}
}

// buildRegions groups provinces into region states.
func (c *converter) buildRegions() {
	for _, st := range c.g.StateOrder {
		for _, p := range c.g.States[st].Provinces {
			o := c.w.ProvOwner[p]
			if o == "" {
				continue
			}
			if c.w.Regions[st] == nil {
				c.w.Regions[st] = map[string]*RegionState{}
			}
			r := c.w.Regions[st][o]
			if r == nil {
				r = &RegionState{State: st, Owner: o}
				c.w.Regions[st][o] = r
			}
			r.Provinces = append(r.Provinces, p)
			r.EU5Size += c.provPeople(p)
		}
	}
}

func (c *converter) countryName(ec *eu5.Country) string {
	for _, k := range []string{ec.NameKey, ec.Tag, ec.Flag} {
		if k == "" {
			continue
		}
		if v, ok := c.w.Names[k]; ok && v != "" {
			if k == ec.NameKey && ec.NameBase != "" {
				// EU5 writes these as "$ADJ$ Revolutionaries", "$ADJ$ Nobles"
				for _, b := range []string{ec.NameBase + "_ADJ", ec.NameBase} {
					if a := c.w.Names[b]; a != "" {
						return a + " " + v
					}
				}
			}
			return v
		}
	}
	if ec.NameKey != "" {
		return prettify(ec.NameKey)
	}
	return ec.Tag
}

func (c *converter) countryAdj(ec *eu5.Country, name string) string {
	for _, k := range []string{ec.NameKey, ec.Tag, ec.Flag} {
		if v, ok := c.w.Names[k+"_ADJ"]; ok && v != "" {
			return v
		}
	}
	return name
}

// setupCountries creates the converted countries with tags, cultures, capital, tech and laws.
func (c *converter) setupCountries() {
	// tech tiers by advances percentile
	var conv []int64
	for id, tag := range c.eu5ToTag {
		if tag != "" {
			conv = append(conv, id)
		}
	}
	sort.Slice(conv, func(i, j int) bool {
		a, b := c.s.Countries[conv[i]], c.s.Countries[conv[j]]
		if a.Advances != b.Advances {
			return a.Advances > b.Advances
		}
		return a.ID < b.ID
	})
	cuts := []float64{0.05, 0.15, 0.30, 0.50, 0.70, 0.85, 1.01}
	for rank, id := range conv {
		ec := c.s.Countries[id]
		tag := c.eu5ToTag[id]
		frac := float64(rank) / float64(max(1, len(conv)))
		tier := 7
		for i, cut := range cuts {
			if frac < cut {
				tier = i + 1
				break
			}
		}
		name := c.countryName(ec)
		cc := &Country{Tag: tag, Kind: "converted", EU5: ec, Name: name, Adj: c.countryAdj(ec, name),
			Color: ec.Color, Color2: ec.Color2, TechTier: tier, Reused: c.g.Countries[tag] != nil}
		if !ec.HasColor {
			cc.Color = hashColor(tag)
		}
		if cc.Reused && ec.ID == c.s.Player && c.s.PlayerName != "" && cc.Name != c.s.PlayerName {
			cc.Name = c.s.PlayerName // the name EU5 showed the player
			cc.Adj = c.countryAdj(ec, cc.Name)
		}
		// Every converted country keeps its EU5 name, also on a re-used Victoria 3
		// tag (e.g. CHI is called "Ou" if that is its name in the EU5 game).
		cc.KeepName = cc.Reused
		cc.Cultures = c.countryCultures(ec)
		cc.Religion = c.religion(ec.PrimaryReligion)
		cc.Literacy = c.countryLiteracy(ec)
		if ec.CustomName != "" && !(cc.KeepName && ec.ID == c.s.Player && c.s.PlayerName != "") {
			cc.Name = ec.CustomName // the name the player gave the country in EU5
			cc.Adj = c.countryAdj(ec, cc.Name)
		}
		c.w.Countries[tag] = cc
	}
	// technology from EU5 advances (date-aware); falls back to tiers by advance count
	c.setupTechs(conv)
	// subjects that are colonial nations become colonial country type
	colonial := map[string]bool{}
	dipMap := c.loadDiplomaticMap()
	for _, r := range c.s.Subjects {
		if r.Kind == "colonial_nation" || dipMap[r.Kind] == "colony" {
			colonial[c.eu5ToTag[r.Second]] = true
		}
	}
	// region info per country
	regionsOf := map[string][]*RegionState{}
	for _, st := range sortedKeys(c.w.Regions) {
		for _, o := range sortedKeys(c.w.Regions[st]) {
			regionsOf[o] = append(regionsOf[o], c.w.Regions[st][o])
		}
	}
	lawMap := c.loadLawMap()
	tiers := c.loadCountryTiers()
	decentral := map[string]bool{}
	for tag, cc := range c.w.Countries {
		if cc.Type == "decentralized" {
			decentral[tag] = true
		}
	}
	for _, tag := range sortedKeys(c.w.Countries) {
		cc := c.w.Countries[tag]
		regs := regionsOf[tag]
		if len(regs) == 0 {
			delete(c.w.Countries, tag)
			continue
		}
		// capital
		if cc.EU5 != nil {
			if l := c.s.Locations[cc.EU5.Capital]; l != nil {
				best := 0.0
				for _, pw := range c.locW[l.Name] {
					if c.w.ProvOwner[pw.Prov] == tag && pw.W > best {
						best, cc.Capital = pw.W, c.g.ProvinceState[pw.Prov]
					}
				}
			}
		} else if def := c.g.Countries[tag]; def != nil {
			cap := def.Node.Str("capital", "")
			for _, r := range regs {
				if r.State == cap {
					cc.Capital = cap
				}
			}
		}
		if cc.Capital == "" {
			bestN := -1.0
			for _, r := range regs {
				v := r.EU5Size + float64(len(r.Provinces))
				if v > bestN {
					bestN, cc.Capital = v, r.State
				}
			}
		}
		// fill missing culture from the population of its land
		if len(cc.Cultures) == 0 {
			w := map[string]float64{}
			for _, r := range regs {
				for _, p := range r.Provinces {
					for k, v := range c.provPops[p] {
						if cu := c.culture(k[0]); cu != "" {
							w[cu] += v
						}
					}
				}
				if len(w) == 0 {
					for k, v := range c.vanillaStateCult[r.State] {
						w[k] += v
					}
				}
			}
			if cu := argmax(w); cu != "" {
				cc.Cultures = []string{cu}
			} else {
				cc.Cultures = []string{"british"}
			}
		}
		if cc.Kind != "converted" {
			continue
		}
		ec := cc.EU5
		switch {
		case colonial[tag]:
			cc.Type = "colonial"
		case ec.GreatPower || cc.TechTier <= 2:
			cc.Type = "recognized"
		default:
			cc.Type = "unrecognized"
		}
		if c.recognizedTag(tag, ec.ID) {
			cc.Type = "recognized"
		}
		if (ec.Government == "republic" || c.holdsElections(ec, lawMap)) && !c.techsOf(cc)["democracy"] {
			// keep republics republics: grant the tech Victoria 3 requires for republican and voting laws
			cc.ExtraTechs = append(cc.ExtraTechs, "democracy")
		}
		c.startingTech(cc)
		c.grantAcademia(cc)
		if laws := c.lawsByVote(cc, lawMap, decentral); laws != nil {
			cc.Laws = laws
		} else {
			cc.Laws = c.lawsFor(cc, ec)
		}
		cc.Tier = c.tierFromRank(cc, ec, len(regionsOf[tag]), tiers)
	}
	for _, tag := range sortedKeys(c.w.Countries) {
		c.w.Order = append(c.w.Order, tag)
	}
	c.logf("Converted world has %d countries.", len(c.w.Countries))
	c.logTaxation()
	c.logSocietalValues()
	c.logElections(lawMap)
	c.logStartingTech()
	c.logEstatePower()
}

// lawsFor picks one law per law group, using only laws the country's
// technology allows (Victoria 3 reverts laws it is not permitted to keep).
func (c *converter) lawsFor(cc *Country, ec *eu5.Country) []string {
	techs := c.techsOf(cc)
	dop := ec.Laws["distribution_of_power_law"]
	parliament := strings.Contains(dop, "parliament") || strings.Contains(dop, "estates_general") ||
		strings.Contains(dop, "senate") || strings.Contains(dop, "diet") || strings.Contains(dop, "cortes")
	advanced := cc.TechTier <= 3
	pref := [][]string{}
	switch ec.Government {
	case "republic":
		pref = append(pref, []string{"law_parliamentary_republic", "law_presidential_republic", "law_monarchy"}, []string{"law_oligarchy", "law_autocracy"})
	case "theocracy":
		pref = append(pref, []string{"law_theocracy", "law_monarchy"}, []string{"law_autocracy"})
	default:
		pref = append(pref, []string{"law_monarchy"})
		if parliament {
			pref = append(pref, []string{"law_oligarchy", "law_autocracy"})
		} else {
			pref = append(pref, []string{"law_autocracy"})
		}
	}
	if c.tech.ReligionHeritage[cc.Religion] == "heritage_islamic" {
		pref = append(pref, []string{"law_people_of_the_book", "law_state_religion"})
	} else {
		pref = append(pref, []string{"law_state_religion"})
	}
	if advanced {
		pref = append(pref,
			[]string{"law_appointed_bureaucrats", "law_hereditary_bureaucrats"},
			[]string{"law_interventionism", "law_traditionalism"},
			[]string{"law_mercantilism", "law_isolationism"},
			[]string{"law_per_capita_based_taxation", "law_land_based_taxation"},
			[]string{"law_tenant_farmers", "law_serfdom"},
			[]string{"law_professional_army", "law_peasant_levies"},
			[]string{"law_censorship", "law_right_of_assembly"},
			[]string{"law_local_police", "law_no_police"},
			[]string{"law_religious_schools", "law_no_schools"},
			[]string{"law_migration_controls"},
		)
	} else {
		pref = append(pref,
			[]string{"law_hereditary_bureaucrats"},
			[]string{"law_traditionalism"},
			[]string{"law_isolationism"},
			[]string{"law_land_based_taxation", "law_consumption_based_taxation"},
			[]string{"law_serfdom"},
			[]string{"law_peasant_levies"},
			[]string{"law_right_of_assembly"},
			[]string{"law_closed_borders"},
		)
	}
	pref = append(pref, []string{"law_national_supremacy"}, []string{"law_no_workers_rights"}, []string{"law_guild_system"})
	var laws []string
	for _, opts := range pref {
		for _, l := range opts {
			if _, known := c.tech.LawGroup[l]; known && !c.tech.HasAll(techs, c.tech.LawReq[l]) {
				continue
			}
			laws = append(laws, l)
			break
		}
	}
	return laws
}

// techsOf returns the technologies a country starts with.
func (c *converter) techsOf(cc *Country) map[string]bool { return cc.StartTechs(c.tech) }

// StartTechs returns the technologies the country starts with.
func (cc *Country) StartTechs(t *v3.TechData) map[string]bool {
	if cc.Techs != nil {
		if len(cc.ExtraTechs) == 0 {
			return cc.Techs
		}
		out := map[string]bool{}
		for k := range cc.Techs {
			out[k] = true
		}
		for _, t := range cc.ExtraTechs {
			out[t] = true
		}
		return out
	}
	tier := cc.TechTier
	if cc.Kind != "converted" {
		tier = 6
	}
	set := t.TierTechs[tier]
	if len(cc.ExtraTechs) == 0 {
		return set
	}
	out := map[string]bool{}
	for k := range set {
		out[k] = true
	}
	for _, t := range cc.ExtraTechs {
		out[t] = true
	}
	return out
}

func (c *converter) loadAdjacency() {
	c.adj = map[string][]string{}
	kv, err := mapping.LoadKV(filepath.Join(c.opt.DataDir, "province_adjacency.txt"))
	if err != nil {
		c.logf("No province_adjacency.txt; empty land will be assigned per state.")
		return
	}
	for k, v := range kv {
		c.adj[k] = strings.Fields(v)
	}
}

// absorbSmall merges EU5 countries that would own only a handful of Victoria 3
// provinces into their overlord or their biggest neighbour. Every extra
// country costs the game AI, market, interest group and journal-entry work,
// so hundreds of one-county states make Victoria 3 noticeably slower.
func (c *converter) absorbSmall() {
	min := c.opt.MinCountryProvinces
	if min <= 0 {
		return
	}
	overlord := map[int64]int64{}
	for _, r := range c.s.Subjects {
		overlord[r.Second] = r.First
	}
	absorbed := 0
	for round := 0; round < 5; round++ {
		size := map[int64]int{}
		for _, o := range c.provOwnerID {
			if o != eu5.Unowned {
				size[o]++
			}
		}
		var small []int64
		for id, n := range size {
			if n < min {
				small = append(small, id)
			}
		}
		sort.Slice(small, func(i, j int) bool {
			if size[small[i]] != size[small[j]] {
				return size[small[i]] < size[small[j]]
			}
			return small[i] < small[j]
		})
		changed := false
		for _, id := range small {
			target := eu5.Unowned
			if ov, ok := overlord[id]; ok && size[ov] >= min {
				target = ov
			}
			if target == eu5.Unowned {
				border := map[int64]int{}
				for p, o := range c.provOwnerID {
					if o != id {
						continue
					}
					for _, q := range c.adj[p] {
						if o2 := c.provOwnerID[q]; o2 != id && o2 != eu5.Unowned {
							border[o2] += 1 + size[o2]/50
						}
					}
				}
				best := -1
				for o2, n := range border {
					if n > best || (n == best && o2 < target) {
						target, best = o2, n
					}
				}
			}
			if target == eu5.Unowned || target == id {
				continue // islands with no neighbours stay independent
			}
			for p, o := range c.provOwnerID {
				if o == id {
					c.provOwnerID[p] = target
				}
			}
			size[target] += size[id]
			size[id] = 0
			absorbed++
			changed = true
			if ec := c.s.Countries[id]; ec != nil {
				name := ec.Tag
				if t := c.s.Countries[target]; t != nil {
					c.report("absorbed %-8s (%d provinces) into %s", name, size[target], t.Tag)
				}
			}
		}
		if !changed {
			break
		}
	}
	if absorbed > 0 {
		c.logf("Merged %d very small countries (under %d Victoria 3 provinces) into their overlord or biggest neighbour (MinCountryProvinces).", absorbed, min)
	}
}

type tierRule struct {
	tier, rank string
	size       int
}

// loadCountryTiers reads data/official/country_tiers.txt: tier = { rank = X size = N }
// (size = most Victoria 3 states held); first match wins.
func (c *converter) loadCountryTiers() []tierRule {
	b, err := os.ReadFile(filepath.Join(c.opt.DataDir, "official", "country_tiers.txt"))
	if err != nil {
		return nil
	}
	var out []tierRule
	for _, n := range pdx.Parse(b) {
		if n.IsBlock {
			out = append(out, tierRule{n.Key, n.Str("rank", ""), n.Int("size", 0)})
		}
	}
	return out
}

func (c *converter) tierFromRank(cc *Country, ec *eu5.Country, states int, rules []tierRule) string {
	if len(rules) == 0 {
		return tierFor(c, cc.Tag)
	}
	for _, r := range rules {
		if r.rank == ec.Rank && (r.size == 0 || states <= r.size) {
			return r.tier
		}
	}
	return "principality"
}

// litScaleValue is the factor that turns EU5 pop literacy into 0..100.
func (c *converter) litScaleValue() float64 {
	if c.litScale == 0 {
		c.litScale = 1
		mx := 0.0
		for _, p := range c.s.Pops {
			if p.Literacy > mx {
				mx = p.Literacy
			}
		}
		if mx > 0 && mx <= 1.0001 {
			c.litScale = 100 // saves that store literacy as a fraction
		}
	}
	return c.litScale
}

// countryLiteracy is the people-weighted literacy (0..100) of the EU5 country's pops.
func (c *converter) countryLiteracy(ec *eu5.Country) float64 {
	c.litScaleValue()
	if c.litScale == 0 {
		c.litScale = 1
		mx := 0.0
		for _, p := range c.s.Pops {
			if p.Literacy > mx {
				mx = p.Literacy
			}
		}
		if mx > 0 && mx <= 1.0001 {
			c.litScale = 100 // saves that store literacy as a fraction
		}
	}
	sum, n := 0.0, 0.0
	for _, id := range ec.Owned {
		l := c.s.Locations[id]
		if l == nil {
			continue
		}
		for _, pid := range l.PopIDs {
			if p := c.s.Pops[pid]; p != nil && p.Size > 0 {
				sum += p.Literacy * c.litScale * p.Size
				n += p.Size
			}
		}
	}
	if n == 0 {
		return 0
	}
	return sum / n
}
