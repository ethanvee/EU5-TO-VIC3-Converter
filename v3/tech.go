package v3

import (
	"eu5tovic3/pdx"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// TechData holds what the converter needs to respect Victoria 3's technology rules.
type TechData struct {
	TierTechs        map[int]map[string]bool    // effect_starting_technology_tier_N_tech -> researched techs
	CountryTechs     map[string]map[string]bool // vanilla 1836 country -> researched techs
	LawGroup         map[string]string
	LawReq           map[string][]string
	BuildingReq      map[string][]string
	BuildingGroup    map[string]string
	BuildingJobs     map[string]float64 // employees per level with the first production method of every group
	BuildingCoastal  map[string]bool    // potential = { is_coastal = yes }
	BuildingInfra    map[string]float64 // infrastructure one level uses
	TaxCapacityTechs map[string]float64 // technologies that add state_tax_capacity_add
	TechEducation    map[string]float64 // technologies that add education access, at a wealth of EduWealth
	PMTaxCapacity    map[string]float64 // production method -> state_tax_capacity_add per level
	PMBureaucracy    map[string]float64 // production method -> country_bureaucracy_add per level
	PMPaperIn        map[string]float64 // production method -> paper used per level
	PMPaperOut       map[string]float64 // production method -> paper made per level
	PMGs             map[string][]string
	BuildingPMGs     map[string][]string
	PMReq            map[string][]string
	PMs              map[string]*PMDef
	ReligionHeritage map[string]string
	Laws             map[string]*LawDef
	Techs            map[string]bool     // every technology that exists
	TechReq          map[string][]string // technology -> unlocking_technologies (all needed)
	TechCategory     map[string]string   // technology -> production, military or society
	UnitReq          map[string][]string // combat unit and ship types -> unlocking_technologies
	UnitCrew         map[string]float64  // ship type -> sailors it needs
	PMSailors        map[string]float64  // production method -> country_sailors_max_add per level
	CharacterTraits  map[string]bool
	// InstitutionMax: technology or law -> institution -> levels it adds to
	// the highest level a country may have (never under 1 nor over 5)
	InstitutionMax map[string]map[string]int
}

// PMDef is what decides whether a building can start on a production method.
type PMDef struct {
	In, Out map[string]float64 // goods used and made per level
	Needs   []string           // unlocking_production_methods (any one will do)
	// Limited: it also needs a law, a principle, a region, a religion or a
	// company, or some laws rule it out
	Limited bool
}

// LawDef is what decides whether a law can be set at game start.
type LawDef struct {
	Group           string
	Progressiveness int
	Techs           []string // unlocking_technologies (any one will do)
	UnlockingLaws   []string // all needed (laws of other groups)
	RequiresLawOr   []string
	Disallowing     []string
	Institution     string
	// education access the law gives: flat, and per level of its institution
	EduFlat, EduPerLevel float64
	// most barracks and conscription center levels per state the law allows (0 = no limit from this law)
	BarrackCap, ConscriptCap int
	// changes to the bureaucracy the people and the institutions cost (-0.25 = 25% less)
	BureaucracyPop, BureaucracyInst float64
}

// EduWealth is the wealth at which education access that grows with people's
// wealth is counted: about the average of a converted world, in which it goes
// from 9 at the start to 10.4 after fifty years.
const EduWealth = 10

// education is the education access that a list of modifiers gives.
func education(n *pdx.Node) float64 {
	return n.Float("state_education_access_add", 0) + EduWealth*n.Float("state_education_access_wealth_add", 0)
}

// HasAll reports whether every tech in req is in set.
func (t *TechData) HasAll(set map[string]bool, req []string) bool {
	for _, r := range req {
		if !set[r] {
			return false
		}
	}
	return true
}

func pmDef(n *pdx.Node) *PMDef {
	p := &PMDef{In: map[string]float64{}, Out: map[string]float64{}, Needs: n.ListOf("unlocking_production_methods")}
	for _, c := range n.Children {
		switch {
		case c.Key == "unlocking_technologies" || c.Key == "unlocking_production_methods":
		case strings.HasPrefix(c.Key, "unlocking_") || strings.HasPrefix(c.Key, "disallowing_"):
			p.Limited = true
		}
	}
	for _, m := range n.Get("building_modifiers").Get("workforce_scaled").Kids() {
		v, err := strconv.ParseFloat(m.Value, 64)
		if err != nil {
			continue
		}
		if g, ok := strings.CutPrefix(m.Key, "goods_input_"); ok {
			p.In[strings.TrimSuffix(g, "_add")] += v
		} else if g, ok := strings.CutPrefix(m.Key, "goods_output_"); ok {
			p.Out[strings.TrimSuffix(g, "_add")] += v
		}
	}
	return p
}

var (
	tierRe    = regexp.MustCompile(`^effect_starting_technology_tier_(\d+)_tech$`)
	instMaxRe = regexp.MustCompile(`^country_institution_([a-z_]+)_max_investment_add$`)
)

// LoadTech reads technologies, starting tech tiers, laws, buildings and production methods.
// LoadTechCached loads the technology data once per game.
func (g *Game) LoadTechCached() *TechData {
	if g.techCache == nil {
		g.techCache = g.LoadTech()
	}
	return g.techCache
}

func (g *Game) LoadTech() *TechData {
	common := filepath.Join(g.Dir, "common")
	t := &TechData{TierTechs: map[int]map[string]bool{}, CountryTechs: map[string]map[string]bool{}, LawGroup: map[string]string{}, LawReq: map[string][]string{},
		BuildingReq: map[string][]string{}, BuildingGroup: map[string]string{}, BuildingJobs: map[string]float64{}, BuildingCoastal: map[string]bool{}, TaxCapacityTechs: map[string]float64{}, TechEducation: map[string]float64{}, PMTaxCapacity: map[string]float64{}, PMBureaucracy: map[string]float64{}, PMPaperIn: map[string]float64{}, PMPaperOut: map[string]float64{}, PMGs: map[string][]string{}, BuildingPMGs: map[string][]string{}, PMReq: map[string][]string{}, PMs: map[string]*PMDef{}, ReligionHeritage: map[string]string{},
		Laws: map[string]*LawDef{}, Techs: map[string]bool{}, TechReq: map[string][]string{}, TechCategory: map[string]string{}, UnitReq: map[string][]string{}, UnitCrew: map[string]float64{}, PMSailors: map[string]float64{}, CharacterTraits: map[string]bool{}, InstitutionMax: map[string]map[string]int{}}
	maxInstitution := func(n *pdx.Node) {
		for _, m := range n.Get("modifier").Kids() {
			if s := instMaxRe.FindStringSubmatch(m.Key); s != nil {
				if v, err := strconv.Atoi(m.Value); err == nil {
					if t.InstitutionMax[n.Key] == nil {
						t.InstitutionMax[n.Key] = map[string]int{}
					}
					t.InstitutionMax[n.Key]["institution_"+s[1]] += v
				}
			}
		}
	}
	for _, dir := range []string{"combat_unit_types", "ship_types"} {
		eachFile(filepath.Join(common, dir), func(f string, ns []*pdx.Node) {
			for _, n := range ns {
				if n.IsBlock {
					t.UnitReq[n.Key] = n.ListOf("unlocking_technologies")
					if v := n.Get("modifier").Float("ship_crew_max_add", 0); v > 0 {
						t.UnitCrew[n.Key] = v
					}
				}
			}
		})
	}
	eachFile(filepath.Join(common, "character_traits"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock {
				t.CharacterTraits[n.Key] = true
			}
		}
	})
	eraTechs := map[string][]string{}
	eachFile(filepath.Join(common, "technology", "technologies"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock {
				era := n.Str("era", "")
				eraTechs[era] = append(eraTechs[era], n.Key)
				t.Techs[n.Key] = true
				t.TechReq[n.Key] = n.ListOf("unlocking_technologies")
				t.TechCategory[n.Key] = n.Str("category", "")
				maxInstitution(n)
				if v := n.Get("modifier").Float("state_tax_capacity_add", 0); v > 0 {
					t.TaxCapacityTechs[n.Key] = v
				}
				if v := education(n.Get("modifier")); v != 0 {
					t.TechEducation[n.Key] = v
				}
			}
		}
	})
	effects := map[int]*pdx.Node{}
	eachFile(filepath.Join(common, "scripted_effects"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if m := tierRe.FindStringSubmatch(n.Key); m != nil && n.IsBlock {
				i, _ := strconv.Atoi(m[1])
				effects[i] = n
			}
		}
	})
	var collect func(n *pdx.Node, out map[string]bool, depth int)
	collect = func(n *pdx.Node, out map[string]bool, depth int) {
		if n == nil || depth > 8 {
			return
		}
		for _, c := range n.Children {
			switch {
			case c.Key == "add_technology_researched":
				out[c.Value] = true
			case c.Key == "add_era_researched":
				for _, tt := range eraTechs[c.Value] {
					out[tt] = true
				}
			case tierRe.MatchString(c.Key) && c.Value == "yes":
				i, _ := strconv.Atoi(tierRe.FindStringSubmatch(c.Key)[1])
				collect(effects[i], out, depth+1)
			case c.IsBlock:
				collect(c, out, depth+1)
			}
		}
	}
	for i := 1; i <= 7; i++ {
		set := map[string]bool{}
		collect(effects[i], set, 0)
		t.TierTechs[i] = set
	}
	// the technologies every vanilla 1836 country starts with
	eachFile(filepath.Join(common, "history", "countries"), func(f string, ns []*pdx.Node) {
		for _, top := range ns {
			for _, cn := range top.Children {
				if tag, ok := strings.CutPrefix(cn.Key, "c:"); ok && cn.IsBlock {
					if t.CountryTechs[tag] == nil {
						t.CountryTechs[tag] = map[string]bool{}
					}
					collect(cn, t.CountryTechs[tag], 0)
				}
			}
		}
	})
	eachFile(filepath.Join(common, "laws"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock && strings.HasPrefix(n.Key, "law_") {
				t.LawGroup[n.Key] = n.Str("group", "")
				t.LawReq[n.Key] = n.ListOf("unlocking_technologies")
				maxInstitution(n)
				t.Laws[n.Key] = &LawDef{Group: n.Str("group", ""), Progressiveness: n.Int("progressiveness", 0),
					Techs: n.ListOf("unlocking_technologies"), UnlockingLaws: n.ListOf("unlocking_laws"),
					RequiresLawOr: n.ListOf("requires_law_or"), Disallowing: n.ListOf("disallowing_laws"), Institution: n.Str("institution", ""),
					EduFlat:         education(n.Get("modifier")),
					EduPerLevel:     education(n.Get("institution_modifier")),
					BarrackCap:      n.Get("modifier").Int("state_building_barrack_max_level_add", 0),
					ConscriptCap:    n.Get("modifier").Int("state_building_conscription_center_max_level_add", 0),
					BureaucracyPop:  n.Get("modifier").Float("state_bureaucracy_population_base_cost_factor_mult", 0),
					BureaucracyInst: n.Get("modifier").Float("country_bureaucracy_investment_cost_factor_mult", 0)}
			}
		}
	})
	pmJobs := map[string]float64{}
	eachFile(filepath.Join(common, "production_methods"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if !n.IsBlock {
				continue
			}
			t.PMReq[n.Key] = n.ListOf("unlocking_technologies")
			t.PMs[n.Key] = pmDef(n)
			if strings.HasPrefix(n.Key, "pm_") {
				jobs := 0.0
				for _, m := range n.Get("building_modifiers").Get("level_scaled").Kids() {
					if strings.HasPrefix(m.Key, "building_employment_") && strings.HasSuffix(m.Key, "_add") {
						if v, err := strconv.ParseFloat(m.Value, 64); err == nil {
							jobs += v
						}
					}
				}
				pmJobs[n.Key] = jobs
				if v := n.Get("state_modifiers").Get("workforce_scaled").Float("state_tax_capacity_add", 0); v > 0 {
					t.PMTaxCapacity[n.Key] = v
				}
				if v := n.Get("country_modifiers").Get("workforce_scaled").Float("country_bureaucracy_add", 0); v > 0 {
					t.PMBureaucracy[n.Key] = v
				}
				if v := n.Get("country_modifiers").Get("workforce_scaled").Float("country_sailors_max_add", 0); v > 0 {
					t.PMSailors[n.Key] = v
				}
				goods := n.Get("building_modifiers").Get("workforce_scaled")
				if v := goods.Float("goods_input_paper_add", 0); v > 0 {
					t.PMPaperIn[n.Key] = v
				}
				if v := goods.Float("goods_output_paper_add", 0); v > 0 {
					t.PMPaperOut[n.Key] = v
				}
			}
		}
	})
	pmgFirst := map[string]string{}
	eachFile(filepath.Join(common, "production_method_groups"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock {
				if pms := n.ListOf("production_methods"); len(pms) > 0 {
					pmgFirst[n.Key] = pms[0]
					t.PMGs[n.Key] = pms
				}
			}
		}
	})
	eachFile(filepath.Join(common, "buildings"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock && strings.HasPrefix(n.Key, "building_") {
				t.BuildingReq[n.Key] = n.ListOf("unlocking_technologies")
				t.BuildingGroup[n.Key] = n.Str("building_group", "")
				t.BuildingCoastal[n.Key] = n.Get("potential").Str("is_coastal", "") == "yes"
				jobs := 0.0
				t.BuildingPMGs[n.Key] = n.ListOf("production_method_groups")
				for _, g := range n.ListOf("production_method_groups") {
					jobs += pmJobs[pmgFirst[g]]
				}
				t.BuildingJobs[n.Key] = jobs
			}
		}
	})
	t.BuildingInfra = buildingInfra(common, t.BuildingGroup)
	for k, n := range g.Religions {
		h := n.Str("heritage", "")
		if h == "" {
			for _, tr := range n.ListOf("traits") {
				if strings.HasPrefix(tr, "heritage_") {
					h = tr
				}
			}
		}
		t.ReligionHeritage[k] = h
	}
	return t
}
