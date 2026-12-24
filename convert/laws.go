package convert

import (
	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Laws from EU5 government, as the ParadoxGameConverters EU5ToVic3 converter does it
// (data/official/law_map.txt): every EU5 government type, law or policy, reform,
// privilege and societal-value leaning a country has is one vote for the Victoria 3
// laws that list it. Per law group the law with most votes wins (a draw goes to the
// less progressive one), unless technology or other laws block it. Without votes,
// the cheapest law that is allowed (no institution, least progressive).

type lawRule struct {
	law                                        string
	gov, policies, reforms, privileges, values map[string]bool
	oldWorldOnly, frontierOnly                 bool
	religions, tags, cultures, notTags, notCul map[string]bool
	onlyGov, elections                         map[string]bool // Elections = eu5 (elections.go)
}

type lawGroupRules struct {
	group string
	laws  []*lawRule
}

// lawGroupOrder: political first, social last (as EU5ToVic3's PoliticalManager).
var lawGroupOrder = []string{"lawgroup_governance_principles", "lawgroup_distribution_of_power", "lawgroup_slavery",
	"lawgroup_citizenship", "lawgroup_education_system", "lawgroup_land_reform", "lawgroup_colonization",
	"lawgroup_church_and_state", "lawgroup_economic_system", "lawgroup_bureaucracy", "lawgroup_army_model", "lawgroup_navy_model",
	"lawgroup_taxation", "lawgroup_trade_policy", "lawgroup_internal_security", "lawgroup_migration", "lawgroup_policing",
	"lawgroup_rights_of_women", "lawgroup_labor_rights", "lawgroup_labour_associations", "lawgroup_childrens_rights",
	"lawgroup_free_speech", "lawgroup_health_system", "lawgroup_welfare"}

// farmingFirst: lawGroupOrder with the farming law before schools, for
// SocietalValues = weighted. Victoria 3's religious schools rule out
// serfdom; deciding schools first blocked it for 68 of the 73 countries that
// lean to serfdom in EU5.
var farmingFirst = func() []string {
	var o []string
	for _, g := range lawGroupOrder {
		switch g {
		case "lawgroup_education_system":
			o = append(o, "lawgroup_land_reform", g)
		case "lawgroup_land_reform":
		default:
			o = append(o, g)
		}
	}
	return o
}()

func (c *converter) loadLawMap() map[string]*lawGroupRules {
	b, err := os.ReadFile(filepath.Join(c.opt.DataDir, "official", "law_map.txt"))
	if err != nil {
		return nil
	}
	out := map[string]*lawGroupRules{}
	for _, g := range pdx.Parse(b) {
		if !g.IsBlock || !strings.HasPrefix(g.Key, "lawgroup_") {
			continue
		}
		gr := &lawGroupRules{group: g.Key}
		for _, l := range g.Children {
			if !l.IsBlock || !strings.HasPrefix(l.Key, "law_") {
				continue
			}
			gr.laws = append(gr.laws, &lawRule{law: l.Key, gov: set(l.ListOf("gov")), policies: set(l.ListOf("policies")),
				reforms: set(l.ListOf("reforms")), privileges: set(l.ListOf("privileges")), values: set(l.ListOf("values")),
				oldWorldOnly: l.Str("old_world_only", "") == "yes", frontierOnly: l.Str("frontier_only", "") == "yes",
				religions: set(l.ListOf("religions")), tags: set(l.ListOf("tags")), cultures: set(l.ListOf("cultures")),
				notTags: set(l.ListOf("not_tags")), notCul: set(l.ListOf("not_cultures")),
				onlyGov: set(l.ListOf("only_gov")), elections: set(l.ListOf("elections"))})
		}
		out[g.Key] = gr
	}
	return out
}

// governmentElements: what an EU5 country has that can vote, and the societal
// value sides it leans to with the weight of their vote (see valueVote).
func governmentElements(ec *eu5.Country, weighted bool) (map[string]bool, map[string]float64) {
	el, vals := map[string]bool{}, map[string]float64{}
	if ec.Government != "" {
		el[ec.Government] = true
	}
	for law, policy := range ec.Laws {
		el[law] = true
		if policy != "" && !(weighted && weightedSilent[policy]) {
			el[policy] = true
		}
	}
	for _, r := range ec.Reforms {
		el[r] = true
	}
	for _, p := range ec.Privileges {
		el[p] = true
	}
	for v, n := range ec.Values {
		i := strings.Index(v, "_vs_")
		w := valueVote(n, weighted)
		if i < 0 || w == 0 {
			continue
		}
		if n < 0 {
			vals[v[:i]] = w
		} else {
			vals[v[i+4:]] = w
		}
	}
	return el, vals
}

func (r *lawRule) score(gov string, el map[string]bool, vals map[string]float64, group string, weighted bool) float64 {
	s := 0.0
	if r.gov[gov] {
		s += 0.01 // fallback vote only
	}
	for e := range el {
		for _, m := range []map[string]bool{r.policies, r.reforms, r.privileges, r.values} {
			if m[e] {
				s++
			}
		}
	}
	for e, w := range vals {
		if weighted && (group == "lawgroup_trade_policy" || group == "lawgroup_citizenship") && w < 1 {
			continue // trade policy and citizenship follow only strong leanings (60+)
		}
		for _, m := range []map[string]bool{r.policies, r.reforms, r.privileges, r.values} {
			if m[e] {
				s += w
			}
		}
		if weighted && extraValueLaws[r.law] == e {
			s += w
		}
	}
	return s
}

// lawBlocked: technology missing, required laws missing, or a conflict with laws already set.
func (c *converter) lawBlocked(law string, have map[string]bool, techs map[string]bool) bool {
	d := c.tech.Laws[law]
	if d == nil {
		return true
	}
	for h := range have {
		for _, x := range d.Disallowing {
			if x == h {
				return true
			}
		}
		if hd := c.tech.Laws[h]; hd != nil {
			for _, x := range hd.Disallowing {
				if x == law {
					return true
				}
			}
		}
	}
	var req []string
	for _, r := range d.UnlockingLaws {
		if rd := c.tech.Laws[r]; rd == nil || rd.Group != d.Group {
			req = append(req, r)
		}
	}
	if len(req) > 0 && !anyIn(req, have) {
		return true
	}
	if len(d.RequiresLawOr) > 0 && !anyIn(d.RequiresLawOr, have) {
		return true
	}
	if len(d.Techs) > 0 && !anyIn(d.Techs, techs) {
		return true
	}
	return false
}

func anyIn(list []string, m map[string]bool) bool {
	for _, x := range list {
		if m[x] {
			return true
		}
	}
	return false
}

func (c *converter) lawVisible(r *lawRule, cc *Country, oldWorld, frontier bool) bool {
	if r.frontierOnly && !frontier {
		return false
	}
	if r.oldWorldOnly && !oldWorld {
		return false
	}
	if len(r.religions) > 0 && !r.religions[cc.Religion] {
		return false
	}
	if len(r.tags) > 0 || len(r.cultures) > 0 {
		ok := r.tags[cc.Tag]
		for _, cu := range cc.Cultures {
			ok = ok || r.cultures[cu]
		}
		if !ok {
			return false
		}
	}
	if r.notTags[cc.Tag] {
		return false
	}
	for _, cu := range cc.Cultures {
		if r.notCul[cu] {
			return false
		}
	}
	return true
}

// lawsByVote sets the laws of a converted country. Returns nil when law_map.txt is missing.
func (c *converter) lawsByVote(cc *Country, lm map[string]*lawGroupRules, decentral map[string]bool) []string {
	if lm == nil {
		return nil
	}
	ec := cc.EU5
	techs := c.techsOf(cc)
	weighted := c.opt.SocietalValues == "weighted"
	el, vals := governmentElements(ec, weighted)
	intent := ""
	if weighted {
		intent = tradeIntent(ec, el)
		techs = c.tradeTech(cc, el, techs)
	}
	byElections, elects := c.electionRules(), c.holdsElections(ec, lm)
	oldWorld := cc.Type != "colonial" && (cc.Capital == "" || c.g.InRegion(cc.Capital, "geographic_region_old_world") || c.g.InRegion(cc.Capital, "old_world"))
	frontier, coastal := false, false
	for _, regs := range c.w.Regions {
		r := regs[cc.Tag]
		if r == nil {
			continue
		}
		if st := c.g.States[r.State]; st != nil && st.Node.Str("naval_exit_id", "") != "" {
			coastal = true
		}
		if !frontier {
			for _, p := range r.Provinces {
				for _, q := range c.adj[p] {
					if decentral[c.w.ProvOwner[q]] {
						frontier = true
						break
					}
				}
				if frontier {
					break
				}
			}
		}
	}
	have := map[string]bool{}
	var laws []string
	order := lawGroupOrder
	hierarchy := ""
	if weighted {
		order = farmingFirst
		// first, because the Edo system rules out a professional army
		if hierarchy = c.hierarchyLaw(cc); hierarchy != "" {
			have[hierarchy] = true
		}
	}
	for _, g := range order {
		gr := lm[g]
		if gr == nil || (g == "lawgroup_navy_model" && !coastal) {
			continue
		}
		type cand struct {
			law   string
			score float64
			prog  int
		}
		var scored []cand
		var free []string
		for _, r := range gr.laws {
			if c.tech.Laws[r.law] == nil || !c.lawVisible(r, cc, oldWorld, frontier) {
				continue
			}
			v := vals
			if byElections {
				if len(r.onlyGov) > 0 && !r.onlyGov[ec.Government] {
					continue
				}
				if !elects && ec.Government != "republic" && isVotingLaw(r.law) {
					v = nil // values alone don't give the vote
				}
			}
			s := r.score(ec.Government, el, v, g, weighted)
			if elects && r.elections[ec.HeirSelection] {
				s += 0.01 // its voting law, unless there are votes for another one
			}
			if s > 0 {
				scored = append(scored, cand{r.law, s, c.tech.Laws[r.law].Progressiveness})
			} else if !c.lawBlocked(r.law, have, techs) {
				free = append(free, r.law)
			}
		}
		sort.SliceStable(scored, func(i, j int) bool {
			if vi, vj := isVotingLaw(scored[i].law), isVotingLaw(scored[j].law); elects && vi != vj {
				return vi
			}
			if scored[i].score != scored[j].score {
				return scored[i].score > scored[j].score
			}
			return scored[i].prog < scored[j].prog
		})
		pick := ""
		for _, s := range scored {
			if !c.lawBlocked(s.law, have, techs) {
				pick = s.law
				break
			}
		}
		if pick == "" {
			pick = c.cheapestLaw(free)
		}
		if weighted {
			if l := c.weightedLaw(cc, gr, el, pick, have, techs); l != "" {
				pick = l
			}
		}
		// countries that share their king have a king
		if g == "lawgroup_governance_principles" && c.sharedCrown[ec.ID] {
			if l := c.firstAllowed(have, techs, "law_monarchy"); l != "" {
				pick = l
			}
		}
		if g == "lawgroup_economic_system" && weighted {
			if l := c.econLaw(ec, el, intent, pick, have, techs); l != "" {
				pick = l
			}
		}
		if g == "lawgroup_trade_policy" && weighted {
			if l := c.tradeLaw(intent, have, techs); l != "" {
				pick = l
			}
		}
		if g == "lawgroup_land_reform" && weighted {
			if l := c.farmingLaw(cc, gr, have, techs, oldWorld); l != "" {
				pick = l
			}
		}
		if g == "lawgroup_taxation" {
			if t := c.eu5Taxation(cc, have, techs); t != "" {
				pick = t
			}
		}
		// literate countries without a schools vote get the church's schools
		if g == "lawgroup_education_system" && (pick == "" || pick == "law_no_schools") && cc.Literacy >= 15 &&
			c.tech.Laws["law_religious_schools"] != nil && !c.lawBlocked("law_religious_schools", have, techs) {
			pick = "law_religious_schools"
		}
		// EU5's basic religious education: the church's schools
		if weighted && g == "lawgroup_education_system" && (pick == "" || pick == "law_no_schools") && ec.Laws["education_masses_law"] == "basic_religious_education" {
			if l := c.firstAllowed(have, techs, "law_religious_schools"); l != "" {
				pick = l
			}
		}
		if pick != "" {
			have[pick] = true
			laws = append(laws, pick)
		}
	}
	if hierarchy != "" {
		laws = append(laws, hierarchy)
	}
	// institutions of the chosen laws: schools at level 3 for literate countries, the rest at 1,
	// as far as the technologies and laws allow
	cc.Institutions = map[string]int{}
	for _, l := range laws {
		if inst := c.tech.Laws[l].Institution; inst != "" {
			lv := 1
			if inst == "institution_schools" && cc.Literacy >= 15 {
				lv = 3
			}
			cc.Institutions[inst] = c.allowedInstitution(inst, lv, techs, laws)
		}
	}
	return laws
}

// allowedInstitution is the level an institution gets when level lv is asked
// for: Victoria 3 keeps it between 1 and what technologies and laws allow.
func (c *converter) allowedInstitution(inst string, lv int, techs map[string]bool, laws []string) int {
	most := 0
	for t := range techs {
		most += c.tech.InstitutionMax[t][inst]
	}
	for _, l := range laws {
		most += c.tech.InstitutionMax[l][inst]
	}
	return max(1, min(lv, most, 5))
}

// permittedLaws replaces the starting laws a country's land doesn't allow
// (can_enact in Victoria 3's laws). It runs when the land is divided:
//   - colonial slavery needs an unincorporated state and frees the slaves in
//     incorporated ones; without such a state, or with most slaves in
//     incorporated states, slave trade keeps the slaves;
//   - frontier colonization needs decentralized land beside a homeland of the
//     country's cultures; for colonial nations, beside any of their land.
func (c *converter) permittedLaws() {
	var changed []string
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		if cc == nil || cc.Kind != "converted" {
			continue
		}
		home, colonies := c.slavesAt(tag)
		for i, l := range cc.Laws {
			var try []string
			switch {
			case l == "law_colonial_slavery" && (!c.ownsUnincorporated(tag) || home > colonies):
				try = []string{"law_slave_trade", "law_legacy_slavery"}
			case l == "law_frontier_colonization" && !c.settlesFrontier(cc):
				try = []string{"law_no_colonial_affairs"}
			default:
				continue
			}
			have := map[string]bool{}
			for j, o := range cc.Laws {
				if j != i {
					have[o] = true
				}
			}
			to := c.firstAllowed(have, c.techsOf(cc), try...)
			if to == "" {
				continue
			}
			if inst := c.tech.Laws[l].Institution; inst != "" && c.tech.Laws[to].Institution != inst {
				delete(cc.Institutions, inst)
			}
			cc.Laws[i] = to
			changed = append(changed, tag+" "+strings.TrimPrefix(l, "law_")+" -> "+strings.TrimPrefix(to, "law_"))
		}
	}
	if len(changed) > 0 {
		c.logf("Laws: %d replaced because Victoria 3 doesn't allow them on the country's land: %s.", len(changed), strings.Join(changed, ", "))
	}
}

func (c *converter) ownsUnincorporated(tag string) bool {
	for _, regs := range c.w.Regions {
		if r := regs[tag]; r != nil && r.Unincorporated {
			return true
		}
	}
	return false
}

// settlesFrontier reports whether Victoria 3 lets the country keep frontier colonization.
func (c *converter) settlesFrontier(cc *Country) bool {
	for st, regs := range c.w.Regions {
		r := regs[cc.Tag]
		if r == nil || (cc.Type != "colonial" && !slices.ContainsFunc(cc.Cultures, func(cu string) bool { return slices.Contains(c.w.Homelands[st], cu) })) {
			continue
		}
		for _, p := range r.Provinces {
			for _, q := range c.adj[p] {
				if o := c.w.Countries[c.w.ProvOwner[q]]; o != nil && o.Type == "decentralized" {
					return true
				}
			}
		}
	}
	return false
}

func (c *converter) cheapestLaw(free []string) string {
	sort.Strings(free)
	best := ""
	for _, l := range free {
		if best == "" {
			best = l
			continue
		}
		ld, bd := c.tech.Laws[l], c.tech.Laws[best]
		lc, bc := ld.Institution != "", bd.Institution != ""
		if lc != bc {
			if !lc {
				best = l
			}
			continue
		}
		if ld.Progressiveness < bd.Progressiveness {
			best = l
		}
	}
	return best
}
