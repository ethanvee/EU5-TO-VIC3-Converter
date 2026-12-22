package convert

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
)

// EU5 rulers, heirs and commanders -> Victoria 3 characters.
//
// Learned from the ParadoxGameConverters EU5ToVic3 converter (Character.cpp,
// character_traits.txt): the ruler, heir and generals, admirals and explorers
// of every converted country keep their name, dynasty, sex, culture, religion
// and age (birth dates move forward as many years as Victoria 3 starts after
// the save, so everyone is as old as in EU5). EU5 traits give a personality
// and conditions, adm/dip/mil give a skill trait and a commander's rank.

// CharacterOut is one create_character of the history.
type CharacterOut struct {
	FirstName, LastName string // localisation keys
	Ruler, Heir         bool
	General, Admiral    bool
	Rank                string // commander_rank_N
	HQ                  string // strategic region of a commander
	Female, Married     bool
	Culture, Religion   string
	Birth               string
	Traits              []string
	LeadsIG             string // the interest group this character leads
}

// noDynasty is the dynasty of EU5 characters without one; its name is
// "(Default)". They get no surname, and Victoria 3 gives them one.
const noDynasty = "default_dynasty"

type skillRule struct {
	sum   int
	prim  string
	trait string
}

type traitRules struct {
	personality, condition, global map[string]string
	ruler, general, admiral        []skillRule
	incompetency, veterancy, age   []string
	disorders                      []string
}

func (c *converter) loadTraitRules() *traitRules {
	r := &traitRules{personality: map[string]string{}, condition: map[string]string{}, global: map[string]string{}}
	b, err := os.ReadFile(filepath.Join(c.opt.DataDir, "official", "character_traits.txt"))
	if err != nil {
		return r
	}
	kv := func(n *pdx.Node, m map[string]string) {
		for _, ch := range n.Children {
			if ch.Key != "" && !ch.IsBlock {
				m[ch.Key] = ch.Value
			}
		}
	}
	for _, n := range pdx.Parse(b) {
		switch n.Key {
		case "personalities":
			kv(n, r.personality)
		case "conditions":
			kv(n, r.condition)
		case "global":
			kv(n, r.global)
		case "ruler", "general", "admiral":
			sr := skillRule{sum: n.Int("sum", 0), prim: n.Str("prim", ""), trait: n.Str("trait", "")}
			switch n.Key {
			case "ruler":
				r.ruler = append(r.ruler, sr)
			case "general":
				r.general = append(r.general, sr)
			default:
				r.admiral = append(r.admiral, sr)
			}
		case "incompetency":
			r.incompetency = n.Values()
		case "veterancy":
			r.veterancy = n.Values()
		case "age":
			r.age = n.Values()
		case "disorders":
			r.disorders = n.Values()
		}
	}
	return r
}

func matchSkill(rules []skillRule, adm, dip, mil int) string {
	total := adm + dip + mil
	for _, r := range rules {
		if total < r.sum {
			continue
		}
		switch r.prim {
		case "":
			return r.trait
		case "adm":
			if adm > dip && adm > mil {
				return r.trait
			}
		case "dip":
			if dip > adm && dip > mil {
				return r.trait
			}
		case "mil":
			if mil > adm && mil > dip {
				return r.trait
			}
		}
	}
	return ""
}

var nonKey = regexp.MustCompile(`[^A-Za-z0-9_]`)

func prettifyKey(k string) string {
	k = strings.TrimPrefix(k, "name_")
	k = strings.TrimSuffix(k, "_dynasty")
	k = strings.TrimPrefix(k, "dynn_")
	k = strings.TrimPrefix(k, "dyn_")
	words := strings.Fields(strings.ReplaceAll(k, "_", " "))
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// nameKey makes a Victoria 3 localisation key for an EU5 name key and records its text.
func (c *converter) nameKey(eu5Key string) string {
	eu5Key = strings.Trim(eu5Key, "\"")
	if eu5Key == "" {
		return ""
	}
	key := "eu5_" + nonKey.ReplaceAllString(eu5Key, "_")
	if _, ok := c.w.CharacterNames[key]; ok {
		return key
	}
	text := c.w.Names[eu5Key]
	if text == "" && strings.Contains(eu5Key, ".") {
		// double names (name_paul.name_alvin) have no key of their own
		var parts []string
		for _, p := range strings.Split(eu5Key, ".") {
			if p == "" || strings.HasSuffix(p, "_language") || strings.HasSuffix(p, "_dialect") {
				continue
			}
			if t := c.w.Names[p]; t != "" {
				parts = append(parts, t)
			} else {
				parts = append(parts, prettifyKey(p))
			}
		}
		text = strings.Join(parts, " ")
	}
	if text == "" {
		text = prettifyKey(eu5Key)
	}
	c.w.CharacterNames[key] = strings.ReplaceAll(text, "\"", "'")
	return key
}

func (c *converter) buildCharacters() {
	c.w.Characters = map[string][]*CharacterOut{}
	c.w.CharacterNames = map[string]string{}
	if len(c.s.Characters) == 0 {
		return
	}
	rules := c.loadTraitRules()
	sy, sm, _ := eu5.ParseDate(c.s.Date)
	shift := 1836 - sy
	if sm >= 7 {
		shift--
	}
	if shift < 0 {
		shift = 0
	}
	// a ruler shared by several countries (personal unions) rules only the biggest
	rulerOf := map[int64]string{}
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		if cc == nil || cc.EU5 == nil || cc.Kind != "converted" {
			continue
		}
		for _, id := range []int64{cc.EU5.Ruler, cc.EU5.Heir} {
			if id == 0 {
				continue
			}
			if o := rulerOf[id]; o == "" || c.w.Countries[o].Pop < cc.Pop {
				rulerOf[id] = tag
			}
		}
	}
	commanders := map[int64][]*eu5.Character{}
	for _, ch := range c.s.Characters {
		if ch.Role != "" && ch.Country >= 0 {
			commanders[ch.Country] = append(commanders[ch.Country], ch)
		}
	}
	// where each country can keep a fleet: the capital's region if it has a port there, else its first port
	portRegion := map[string]string{}
	for o, states := range c.fleetPorts() {
		for _, st := range sortedKeys(states) {
			reg := c.g.StrategicOf[st]
			if cc := c.w.Countries[o]; portRegion[o] == "" || (cc != nil && reg == c.g.StrategicOf[cc.Capital]) {
				portRegion[o] = reg
			}
		}
	}
	nRulers, nHeirs, nCommanders := 0, 0, 0
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		if cc == nil || cc.EU5 == nil || cc.Kind != "converted" || cc.Type == "decentralized" {
			continue
		}
		e := cc.EU5
		make1 := func(ch *eu5.Character, role string) *CharacterOut {
			o := &CharacterOut{FirstName: c.nameKey(ch.FirstName), Female: ch.Female}
			if o.FirstName == "" {
				o.FirstName = c.nameKey(map[bool]string{false: "name_bob", true: "name_bobbina"}[ch.Female])
			}
			if d := c.s.Dynasties[ch.Dynasty]; d != "" && d != noDynasty {
				o.LastName = c.nameKey(d)
			}
			if ch.Culture >= 0 {
				o.Culture = c.culture(ch.Culture)
			}
			if o.Culture == "" && len(cc.Cultures) > 0 {
				o.Culture = cc.Cultures[0]
			}
			if ch.Religion >= 0 {
				o.Religion = c.religion(ch.Religion)
			}
			if o.Religion == "" {
				o.Religion = cc.Religion
			}
			age := 0
			if ch.Birth != "" {
				by, bm, bd := eu5.ParseDate(ch.Birth)
				age = sy - by
				ny := by + shift
				if ny > 1835 || (ny == 1835 && bm == 12 && bd == 31) {
					ny, bm, bd = 1835, 12, 31
				}
				o.Birth = strconv.Itoa(ny) + "." + strconv.Itoa(bm) + "." + strconv.Itoa(bd)
			}
			adm, dip, mil := int(math.Round(ch.Adm)), int(math.Round(ch.Dip)), int(math.Round(ch.Mil))
			traits := map[string]bool{}
			for _, t := range ch.Traits {
				if p := rules.personality[t]; p != "" {
					traits[p] = true
					break
				}
			}
			for _, t := range ch.Traits {
				if p := rules.condition[t]; p != "" {
					traits[p] = true
				}
			}
			skillRules := rules.ruler
			if role == "general" {
				o.General = true
				skillRules = rules.general
			} else if role == "admiral" || role == "explorer" {
				o.Admiral = true
				skillRules = rules.admiral
			}
			if t := matchSkill(skillRules, adm, dip, mil); t != "" {
				traits[t] = true
			}
			if g := rules.global[role]; g != "" {
				traits[g] = true
			}
			if o.General || o.Admiral {
				rank := int(math.Round(ch.Mil / 20))
				if rank < 1 {
					rank = 1
				}
				if rank > 5 {
					rank = 5
				}
				o.Rank = "commander_rank_" + strconv.Itoa(rank)
				o.HQ = c.g.StrategicOf[cc.Capital]
				if o.Admiral {
					// an admiral needs a naval headquarters: a region where the country has a port;
					// a country without one gets a general instead (Victoria 3 refuses the admiral)
					if reg := portRegion[tag]; reg != "" {
						o.HQ = reg
					} else {
						o.Admiral, o.General = false, true
					}
				}
			}
			seed := 0
			if o.FirstName != "" {
				seed = int(o.FirstName[len(o.FirstName)-1])
			}
			pick := func(l []string, s int) string {
				if len(l) == 0 {
					return ""
				}
				return l[s%len(l)]
			}
			if len(traits) == 0 && adm+dip+mil <= 70 {
				traits[pick(rules.incompetency, seed*17+11)] = true
			}
			if (o.General || o.Admiral) && len(traits) <= 1 && mil >= 80 {
				traits[pick(rules.veterancy, seed*14+82)] = true
			}
			if len(traits) <= 1 && age > 70 {
				traits[pick(rules.age, seed*11+51)] = true
			}
			if age < 15 && ch.Birth != "" {
				traits["trait_child"] = true
			}
			for t := range traits {
				if t != "" && c.tech.CharacterTraits[t] {
					o.Traits = append(o.Traits, t)
				}
			}
			sort.Strings(o.Traits)
			return o
		}
		ruler := c.s.Characters[e.Ruler]
		if ruler != nil && rulerOf[e.Ruler] == tag {
			o := make1(ruler, "")
			o.Ruler = true
			o.Married = c.s.Characters[e.Consort] != nil
			c.w.Characters[tag] = append(c.w.Characters[tag], o)
			nRulers++
		}
		if heir := c.s.Characters[e.Heir]; heir != nil && e.Heir != e.Ruler && rulerOf[e.Heir] == tag {
			o := make1(heir, "")
			o.Heir = true
			c.w.Characters[tag] = append(c.w.Characters[tag], o)
			nHeirs++
		}
		cs := commanders[e.ID]
		sort.Slice(cs, func(i, j int) bool { return cs[i].ID < cs[j].ID })
		for _, ch := range cs {
			if ch.ID == e.Ruler || ch.ID == e.Heir {
				continue
			}
			c.w.Characters[tag] = append(c.w.Characters[tag], make1(ch, ch.Role))
			nCommanders++
		}
	}
	c.logf("Characters: %d rulers, %d heirs and %d generals, admirals and explorers keep their EU5 names, dynasties, traits and ages (birth dates +%d years, as Victoria 3 starts that much later).",
		nRulers, nHeirs, nCommanders, shift)
}

// electsRuler tells whether Victoria 3 elects the ruler under these laws: in a
// republic whose people vote. Without a voting law a republic is a dictatorship.
func electsRuler(laws []string) bool {
	has := func(l string) bool { return slices.Contains(laws, l) }
	return (has("law_presidential_republic") || has("law_parliamentary_republic")) && slices.ContainsFunc(votingLaws, has)
}

// electedRulers lets an elected ruler lead the country's strongest ruling
// interest group (RulingGroups = estates). Such a country elects the leader of a
// ruling group, so Victoria 3 replaces a ruler who leads none. A dictator or
// monarch isn't allowed to lead a group.
func (c *converter) electedRulers() {
	n := 0
	for _, tag := range sortedKeys(c.w.Characters) {
		cc := c.w.Countries[tag]
		if cc == nil || len(cc.RulingGroups) == 0 || !electsRuler(cc.Laws) {
			continue
		}
		for _, ch := range c.w.Characters[tag] {
			if ch.Ruler && !slices.Contains(ch.Traits, "trait_child") {
				ch.LeadsIG = cc.RulingGroups[0]
				n++
			}
		}
	}
	if n > 0 {
		c.logf("Rulers: %d elected rulers of republics lead the strongest ruling interest group, so that Victoria 3 keeps them.", n)
	}
}

// buildRivalsAndTruces turns EU5 rivalries into rivalry pacts and EU5 truces into truces.
func (c *converter) buildRivalsAndTruces() {
	ok := func(tag string) bool {
		cc := c.w.Countries[tag]
		return cc != nil && cc.Type != "decentralized"
	}
	// Victoria 3 keeps a rivalry only while the rival is diplomatically relevant (in practice:
	// countries with land in the same strategic region, or two big powers) and relations
	// stay below cordial (so not with an ally); others break on day one with an error
	regions := map[string]map[string]bool{}
	pop := map[string]int{}
	for st, owners := range c.w.Regions {
		for o, r := range owners {
			if regions[o] == nil {
				regions[o] = map[string]bool{}
			}
			regions[o][c.g.StrategicOf[st]] = true
			pop[o] += r.Total
		}
	}
	relevant := func(a, b string) bool {
		if pop[a] >= 10e6 && pop[b] >= 10e6 {
			return true
		}
		for r := range regions[a] {
			if regions[b][r] {
				return true
			}
		}
		return false
	}
	friends := map[[2]string]bool{}
	for _, p := range c.w.Pacts {
		friends[[2]string{p.First, p.Second}] = true
		friends[[2]string{p.Second, p.First}] = true
	}
	seen := map[[2]string]bool{}
	rivals, truces, dropped := 0, 0, 0
	for _, r := range c.s.Rivals {
		a, b := c.eu5ToTag[r[0]], c.eu5ToTag[r[1]]
		if a == "" || b == "" || a == b || !ok(a) || !ok(b) || seen[[2]string{a, b}] {
			continue
		}
		// recognized and unrecognized countries (and colonies) are not relevant to each other:
		// in the V1.20 playtest 147 of 148 broken rivalries mixed country types
		ta, tb := c.w.Countries[a].Type, c.w.Countries[b].Type
		if ta != tb || ta == "colonial" || !relevant(a, b) || friends[[2]string{a, b}] {
			dropped++
			continue
		}
		seen[[2]string{a, b}] = true
		c.w.Pacts = append(c.w.Pacts, Pact{First: a, Second: b, Type: "rivalry"})
		rivals++
	}
	sy, sm, sd := eu5.ParseDate(c.s.Date)
	for _, t := range c.s.Truces {
		a, b := c.eu5ToTag[t.A], c.eu5ToTag[t.B]
		if a == "" || b == "" || a == b || !ok(a) || !ok(b) || seen[[2]string{"truce" + a, b}] || seen[[2]string{"truce" + b, a}] {
			continue
		}
		ey, em, ed := eu5.ParseDate(t.End)
		months := int(math.Round(float64((ey-sy)*365+(em-sm)*30+(ed-sd)) / 30.417))
		if months <= 0 {
			continue
		}
		seen[[2]string{"truce" + a, b}] = true
		c.w.Pacts = append(c.w.Pacts, Pact{First: a, Second: b, Type: "truce", Months: months})
		truces++
	}
	c.logf("Diplomacy: %d EU5 rivalries and %d truces carried over (%d rivalries dropped: Victoria 3 would break them at once, the rival being out of reach, of another country type (recognized / unrecognized / colonial) or an ally).", rivals, truces, dropped)
}
