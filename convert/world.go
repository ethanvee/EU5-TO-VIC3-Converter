// Package convert turns an EU5 save into a Victoria 3 start-date world.
package convert

import (
	"eu5tovic3/eu5"
	"eu5tovic3/mapping"
	"eu5tovic3/v3"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Options controls the conversion.
type Options struct {
	PopulationMode      string  // vanilla | eu5 | blend
	MergeNatives        bool    // neighbouring native states of one culture share a nation
	MinCountryProvinces int     // countries owning fewer V3 provinces are absorbed (0 = keep all)
	CityNames           string  // owner (EU5 names in the owner's language, default) | location (in each location's own culture) | vanilla
	Cultures            string  // eu5 (every EU5 culture its own Victoria 3 culture, default) | vanilla (matched to vanilla cultures)
	Economy             string  // eu5 (buildings from the EU5 economy, default) | vanilla (vanilla 1836 buildings)
	EconomySize         float64 // world total of the generated buildings, x vanilla 1836 (default 1)
	IndustryWeight      string  // tier (EU5 production buildings by their step, default) | level (V1.24)
	WealthBase          string  // economic (EU5 economic base, no control, default) | tax (V1.24)
	Homelands           string  // eu5 (where the culture lived in EU5, default) | share (V1.24)
	ColonyConversion    string  // fading (recent EU5 colonies assimilate and convert faster; default) | off (V1.24)
	ArmySize            string  // eu5 (men, expected army size, manpower; levies as conscripts; default) | regiments (every EU5 regiment once, V1.24)
	Sailors             string  // fleets (naval administrations for the crews each fleet needs, default) | vanilla (where they stood in 1836, V1.24)
	Canals              string  // eu5 (a Suez or Panama Canal dug in EU5 is there from the start, default) | vanilla (never, V1.24)
	Truces              string  // eu5 (what is left of EU5's truces, five years at most, default) | off (none, V1.24)
	Unions              string  // eu5 (unions become personal unions, leagues and guarantees treaties, default) | off (nothing holds them together, V1.24)
	Relations           string  // eu5 (relations from EU5's opinions, marriages, rivalries and wars, default) | allies (only allies like each other, V1.24)
	Taxation            string  // eu5 (tax law and tax level from who paid EU5's taxes and how much, default) | off (law_map.txt votes, V1.24)
	SocietalValues      string  // weighted (EU5 societal values vote by strength; farming law from serfdom leaning, nobles and peasants; trade and economic system from the free trade leaning, burghers and policies, default) | off (V1.24)
	StartingTech        string  // vanilla (every settled country gets the technologies vanilla's tiers 1-5 start with, default) | off (V1.24)
	ProductionMethods   string  // vanilla (buildings start on better methods as often as vanilla 1836's, default) | first (on the simplest ones, V1.24)
	Universities        string  // countries (Academia for countries with EU5 universities, levels shared between countries first; default) | states (between all states, V1.24)
	TechRanking         string  // size (big countries ranked among big ones, small among small; default) | world (all together, as in the ParadoxGameConverters converter)
	CK3Cultures         string  // closest (cultures of a CK3 campaign take after the vanilla culture closest to them, default) | language (after the rough EU5 language the CK3 converter gives them, V1.24)
	FormableCountries   string  // eu5 (converted cultures count as the vanilla culture they are made from when a nation is formed, default) | vanilla (V1.24)
	HolyRomanEmpire     string  // power_bloc (the Holy Roman Empire is a power bloc led by the emperor, default) | off (V1.24)
	HistoricalEvents    string  // adapted (Victoria 3's historical events happen where the converted world has countries for them, default) | vanilla (V1.24)
	LiteracyEffects     string  // adapted (what people do because they can read starts as strong as in a normal game, default) | vanilla (the normal rules, V1.24)
	TradeCenters        string  // eu5 (by each country's part of EU5's foreign trade, default) | vanilla (where they were in 1836, V1.24)
	StartingTrade       string  // needs (imports of what industries lack and transit rights for landlocked traders at the start, default) | off (V1.24)
	// RulingGroups: estates (the strongest EU5 estates by power become the
	// ruling interest groups; default) | off (Victoria 3 forms the government).
	// StrongCrown: on (countries with absolute rule or 65%+ crown power get a
	// modifier that weakens the armed forces and eases reforms, fading over 20
	// years; default) | off.
	RulingGroups string
	StrongCrown  string
	// Laws (with SocietalValues = weighted). SlaveryLaw: slaves (banned where
	// EU5 has no slaves; default) | legacy (legacy slavery there). WorkerLaws:
	// eu5 (combination acts from EU5's Restricted Worker Unions and with
	// interventionism unless EU5 protects the guilds, otherwise guilds;
	// default) | unions (only from Restricted Worker Unions) |
	// votes (law_map.txt). Bureaucrats: eu5 (EU5's cabinet
	// and examination laws first; default) | votes (law_map.txt and the
	// nobles' power only). Elections: eu5 (countries that elect their ruler in
	// EU5 vote, kingdoms stay kingdoms; default) | votes (a liberal leaning
	// alone makes a parliamentary republic, V1.24).
	SlaveryLaw, WorkerLaws, Bureaucrats, Elections string
	// SlavePops: eu5 (EU5 slaves become slave pops where the country's law
	// allows slavery; default) | free (they become free people).
	SlavePops string
	// Bureaucracy: enough (administrations and centralization for the
	// bureaucracy a country uses, and paper mills to supply them; default) |
	// control (administrations from EU5 control only).
	Bureaucracy string
	// Unclothed: EU5 religions whose followers go unclothed in portraits
	// (UnclothedPortraits = on, the default; TabooSource eu5 and ck3 do it as well)
	Unclothed map[string]bool
	DataDir   string
	Defs      *eu5.Defs // EU5 culture, language and religion definitions (game + mods)
	// TabooSource: group (default: taboos of the religion group only) | eu5 (also
	// from EU5 goods rules, data/religion_taboos.txt and unclothed portraits) |
	// ck3 (eu5 plus the tenets of the CK3 save's faiths). Taboos holds what
	// LoadTaboos read for eu5 and ck3.
	TabooSource string
	Taboos      *Taboos
	// AcceptedCultures: primary (default: up to three EU5 accepted cultures are
	// primary cultures) | share | modifier (acceptance modifiers instead).
	AcceptedCultures string
	// UnownedLand: natives (default: tribal land joins a country only when it
	// holds half the state) | neighbours (also the nearest country holding land
	// in the state, not a colonial nation, capital on the same continent).
	UnownedLand string
	// RankMode: scaled (prestige needed for a rank scaled to the 1836 number of
	// countries; default) | vanilla (V1.24). GreatPowerLegacy: the top N EU5
	// great powers start with prestige that fades over 20 years (default 8;
	// 0 = off, V1.24).
	RankMode         string
	GreatPowerLegacy int
	// CultureGoods: new (cultures the converter creates get obsessions from
	// their EU5 culture's goods demand; default) | off (V1.24).
	CultureGoods string
}

// NewReligion is a Victoria 3 religion created for an EU5 religion without a match.
type NewReligion struct {
	Key, Name, Heritage, Icon string
	Color                     [3]float64
	Taboos                    []string
}

// NewCulture is a Victoria 3 culture made for an EU5 culture (one to one). It
// copies the traits, names and graphics of Base, the vanilla culture the EU5
// culture would otherwise have become.
type NewCulture struct {
	Key, Name, Base, Religion string
	Color                     [3]int
	EU5                       string
	// Obsessions replace those of Base when set (CultureGoods = new).
	Obsessions []string
}

// Country is a Victoria 3 country in the converted world.
type Country struct {
	Tag  string
	Kind string // converted | vanilla | native
	EU5  *eu5.Country
	Name string
	Adj  string
	// KeepName: a reused Victoria 3 tag that still gets its EU5 name (the player's country).
	KeepName        bool
	Color           [3]int
	Color2          [3]int
	Type            string
	Tier            string
	Cultures        []string
	Religion        string
	Capital         string
	MarketCapital   string // where its market is connected to, when that isn't the capital (markets.go)
	TechTier        int
	Laws            []string
	Politics        string
	ExtraTechs      []string
	Literacy        float64
	Reused          bool
	Wealth          string
	Techs           map[string]bool // technologies from EU5 advances (nil = use the tier effect)
	Institutions    map[string]int
	TaxLevel        string // Taxation = eu5: Victoria 3 tax level (high, low, very_low; "" = the game's default, medium)
	SocialHierarchy string // SocietalValues = weighted: Victoria 3 social hierarchy for the country definition ("" = keep the vanilla tag's)
	// Acceptance is the extra cultural acceptance per culture from EU5
	// accepted (+20) and tolerated (+10) cultures (AcceptedCultures all/share/modifier).
	Acceptance map[string]int
	// PrestigeLegacy is the starting prestige from the country's EU5 great
	// power standing; it fades to 0 over LegacyMonths.
	PrestigeLegacy int
	// RulingGroups are the ruling interest groups from the EU5 estates
	// (RulingGroups = estates); StrongCrown is set for countries that get the
	// strong crown modifier (StrongCrown = on).
	RulingGroups []string
	StrongCrown  bool
}

// PopOut is one create_pop line.
type PopOut struct {
	Culture, Religion string
	Size              int
	Slaves            bool
}

// RegionState is the part of a state owned by one country.
type RegionState struct {
	State          string
	Owner          string
	Provinces      []string
	Pops           []PopOut
	EU5Size        float64 // people
	Total          int
	Unincorporated bool
	Literacy       float64 // EU5 literacy of the people here, 0..100; -1 = unknown
	RecentColony   bool    // ColonyConversion = fading: most of its people live in places colonised recently
}

// Pact is a diplomatic pact.
type Pact struct {
	First, Second, Type string
	Months              int // truces: months left
}

// World is the converted world.
type World struct {
	Countries map[string]*Country
	Order     []string
	ProvOwner map[string]string
	Regions   map[string]map[string]*RegionState // state -> owner -> region
	Homelands map[string][]string
	Claims    map[string][]string
	Pacts     []Pact
	// Transit: treaties by which the second country trades through the ports of
	// the first (StartingTrade = needs)
	Transit []Pact
	// Trade is what trade centers import and export at the start (StartingTrade
	// = needs, and the opium of the Opium Wars)
	Trade []TradeLine
	// Formables: countries that can be formed (FormableCountries = eu5; nil = as in vanilla)
	Formables *Formables
	// Empire is the Holy Roman Empire as a power bloc (nil = none)
	Empire *Empire
	// Canals are the global variables of the canals that stand from the start (Canals = eu5)
	Canals []string
	// Relations between countries (first tag < second tag), -100 to 100, with
	// Relations = eu5; nil = 60 between allies
	Relations map[[2]string]int
	// Events: Victoria 3's historical events for this world (HistoricalEvents = adapted; nil = none)
	Events *Events
	// Readers is the part of the people that can read at the start (0 to 1),
	// with LiteracyEffects = adapted; 0 = leave the game's rules as they are
	Readers float64
	// RankScale multiplies the prestige thresholds of the country ranks
	// (1 = vanilla). See rankScale.
	RankScale    float64
	Buildings    map[string]map[string][]*buildingOut // state -> owner -> buildings
	CultureMap   map[int]string
	ReligionMap  map[int]string
	Report       []string
	NewReligions []*NewReligion
	// UnclothedReligions are new religions whose followers go unclothed in
	// portraits, as in EU5 (TabooSource eu5 or ck3).
	UnclothedReligions []string
	NewCultures        []*NewCulture
	// CultureNames are EU5 names for vanilla cultures an EU5 culture of the same key maps onto.
	CultureNames map[string]string
	// Arable is the arable land of states whose EU5 population needed more
	// than vanilla (state region -> new arable_land).
	Arable map[string]int
	// RoadInfra is the infrastructure EU5 roads give (state -> owner -> points).
	RoadInfra map[string]map[string]int
	// Formations are the armies and fleets converted from EU5 (tag -> formations).
	Formations map[string][]Formation
	// Characters are the converted rulers, heirs and commanders (tag -> characters).
	Characters map[string][]*CharacterOut
	// CityNames are EU5 names for Victoria 3 hubs (HUB_NAME_<STATE>_<kind> -> name).
	CityNames map[string]string
	// CharacterNames is the text of the name keys the characters use.
	CharacterNames map[string]string
	Game           *v3.Game
	Save           *eu5.Save
	// Flags are EU5's coats of arms; nil keeps the plain flags in the owner's colours.
	Flags *eu5.Flags
	Names map[string]string
}

type converter struct {
	opt               Options
	s                 *eu5.Save
	g                 *v3.Game
	pm                *mapping.ProvinceMapping
	w                 *World
	logf              func(string, ...any)
	locW              map[string][]provWeight       // eu5 location -> v3 provinces with weight (fraction of location)
	mainLoc           map[string]string             // v3 province -> dominant eu5 location
	locPops           map[string]map[[2]int]float64 // eu5 location -> (culture,religion) -> people
	provPops          map[string]map[[2]int]float64 // v3 province -> (culture,religion) -> people
	eu5ToTag          map[int64]string
	leftTag           map[int64]string // EU5 country -> the tag it left to a nation that can be formed
	pmShares          map[methodGroup][]float64
	provOwnerID       map[string]int64
	vanillaStateTotal map[string]float64
	vanillaStateCult  map[string]map[string]float64
	vanillaStateRel   map[string]map[string]float64
	vanillaStateCR    map[string]map[[2]string]float64
	taken             map[string]bool
	statePos          map[string][2]float64
	tech              *v3.TechData
	adj               map[string][]string
	coast             map[string]bool // provinces that border the sea (coast.go)
	cultRules         []*cultureRule
	ck3Cultures       map[string]string          // data/ck3_cultures.txt
	geoScore          map[int]map[string]float64 // EU5 culture id -> V3 culture -> people living among it
	cultCache         map[cultKey]string
	homes             *homelandData  // homelands.go
	geoCulture        map[int]string // EU5 culture id -> V3 culture by geography
	cultureBase       map[int]string // EU5 culture id -> the vanilla culture it matches
	newCulture        map[string]*NewCulture
	cultRelPeople     map[int]map[int]float64
	cultureHow        map[int]string
	continentOf       map[string]string
	provLit           map[string][2]float64
	wealth            []step
	litScale          float64
	lawFacts          map[int64]*lawFact       // lawrules.go
	sharedCrown       map[int64]bool           // EU5 countries in a union (unions.go)
	burStats          bureaucracyStats         // bureaucracy.go
	eu5Unis           map[string]float64       // V3 tag -> EU5 universities on its land (universities.go)
	academia          []string                 // countries that got Academia for them
	nations           map[string]*v3.Formation // historical.go
	lands             *marketLand              // markets.go
	opium             *opiumDeal               // opium.go
}

type provWeight struct {
	Prov string
	W    float64
}

func (c *converter) report(f string, a ...any) { c.w.Report = append(c.w.Report, fmt.Sprintf(f, a...)) }

// Convert runs the whole conversion.
func Convert(s *eu5.Save, g *v3.Game, pm *mapping.ProvinceMapping, names map[string]string, opt Options, logf func(string, ...any)) (*World, error) {
	c := &converter{opt: opt, s: s, g: g, pm: pm, logf: logf, taken: map[string]bool{}}
	c.w = &World{Countries: map[string]*Country{}, ProvOwner: map[string]string{}, Regions: map[string]map[string]*RegionState{},
		Homelands: map[string][]string{}, Claims: map[string][]string{}, Buildings: map[string]map[string][]*buildingOut{},
		Game: g, Save: s, Names: names}
	c.tech = g.LoadTechCached()
	c.loadAdjacency()
	c.loadCoast()
	c.loadStatePositions()
	c.prepareContinents()
	c.prepareGeography()
	c.prepareVanilla()
	if err := c.mapIdentities(); err != nil {
		return nil, err
	}
	c.assignOwnership()
	c.readUnions()
	c.absorbSmall()
	c.assignTags()
	c.fillUnowned()
	c.buildRegions()
	c.setupCountries()
	c.buildPops()
	c.applyAcceptedCultures()
	c.applyCultureGoods()
	c.raiseArableLand()
	c.buildHomelandsAndClaims()
	c.permittedLaws()
	c.settleSlaves()
	c.logHomelands()
	c.markRecentColonies()
	c.buildDiplomacy()
	c.buildRivals()
	c.buildTruces()
	c.buildRelations()
	c.joinMarkets()
	c.buildBuildings()
	c.fitArableToJobs()
	c.buildCharacters()
	c.buildCityNames()
	c.rankScale()
	c.greatPowerLegacy()
	c.estateGovernment()
	c.electedRulers()
	c.formables()
	c.holyRomanEmpire()
	c.historicalEvents()
	c.readers()
	c.finalChecks()
	return c.w, nil
}

// ---------- geography ----------

func (c *converter) prepareGeography() {
	c.locW = map[string][]provWeight{}
	c.mainLoc = map[string]string{}
	locTot := map[string]float64{}
	for prov := range c.g.ProvinceState {
		area := c.pm.Area[prov]
		if area == 0 {
			area = 1
		}
		best, bestS := "", -1.0
		for _, sh := range c.pm.Links[prov] {
			locTot[sh.Location] += area * sh.Share
			if sh.Share > bestS {
				best, bestS = sh.Location, sh.Share
			}
		}
		c.mainLoc[prov] = best
	}
	for prov := range c.g.ProvinceState {
		area := c.pm.Area[prov]
		if area == 0 {
			area = 1
		}
		for _, sh := range c.pm.Links[prov] {
			if t := locTot[sh.Location]; t > 0 {
				c.locW[sh.Location] = append(c.locW[sh.Location], provWeight{prov, area * sh.Share / t})
			}
		}
	}
	missing := 0
	for prov := range c.g.ProvinceState {
		if len(c.pm.Links[prov]) == 0 {
			missing++
		}
	}
	if missing > 0 {
		c.logf("WARNING: %d Victoria 3 provinces have no EU5 mapping (the mapping may be out of date).", missing)
	}
	// pops per location and per province
	c.locPops = map[string]map[[2]int]float64{}
	for _, l := range c.s.Locations {
		if l.Name == "" || len(l.PopIDs) == 0 {
			continue
		}
		m := map[[2]int]float64{}
		for _, pid := range l.PopIDs {
			p := c.s.Pops[pid]
			if p == nil || p.Size <= 0 {
				continue
			}
			m[[2]int{p.Culture, p.Religion}] += p.Size * 1000
		}
		c.locPops[l.Name] = m
	}
	c.provPops = map[string]map[[2]int]float64{}
	unmappedPeople := 0.0
	for loc, m := range c.locPops {
		ws := c.locW[loc]
		if len(ws) == 0 {
			for _, v := range m {
				unmappedPeople += v
			}
			continue
		}
		for _, pw := range ws {
			pp := c.provPops[pw.Prov]
			if pp == nil {
				pp = map[[2]int]float64{}
				c.provPops[pw.Prov] = pp
			}
			for k, v := range m {
				pp[k] += v * pw.W
			}
		}
	}
	if unmappedPeople > 0 {
		c.logf("Note: %.0f EU5 people live in locations that do not overlap any Victoria 3 land province.", unmappedPeople)
	}
}

func (c *converter) prepareVanilla() {
	c.vanillaStateTotal = map[string]float64{}
	c.vanillaStateCult = map[string]map[string]float64{}
	c.vanillaStateRel = map[string]map[string]float64{}
	c.vanillaStateCR = map[string]map[[2]string]float64{}
	for _, p := range c.g.VanillaPops {
		if _, ok := c.g.States[p.State]; !ok {
			continue
		}
		rel := p.Religion
		if rel == "" {
			rel = c.g.Cultures[p.Culture]
		}
		c.vanillaStateTotal[p.State] += p.Size
		if c.vanillaStateCult[p.State] == nil {
			c.vanillaStateCult[p.State] = map[string]float64{}
			c.vanillaStateRel[p.State] = map[string]float64{}
			c.vanillaStateCR[p.State] = map[[2]string]float64{}
		}
		c.vanillaStateCult[p.State][p.Culture] += p.Size
		c.vanillaStateRel[p.State][rel] += p.Size
		c.vanillaStateCR[p.State][[2]string{p.Culture, rel}] += p.Size
	}
}

// ---------- ownership ----------

func (c *converter) locByName(name string) *eu5.Location { return c.s.LocByName[name] }

func (c *converter) assignOwnership() {
	c.provOwnerID = map[string]int64{}
	allVotes := map[string]map[int64]float64{}
	for prov := range c.g.ProvinceState {
		votes := map[int64]float64{}
		allVotes[prov] = votes
		for _, sh := range c.pm.Links[prov] {
			l := c.locByName(sh.Location)
			if l == nil {
				continue
			}
			o := l.Owner
			if _, ok := c.s.Countries[o]; !ok {
				o = eu5.Unowned
			}
			votes[o] += sh.Share
		}
		best, bestV := eu5.Unowned, 0.0
		for o, v := range votes {
			if v > bestV || (v == bestV && o < best) {
				best, bestV = o, v
			}
		}
		c.provOwnerID[prov] = best
	}
	c.keepSmallCountries(allVotes)
}

// keepSmallCountries makes sure every EU5 country with land survives: a country
// that wins no Victoria 3 province by plurality (Victoria 3 provinces are often
// larger than its EU5 locations) gets the province where it owns the largest
// share, taken from an owner that keeps at least one other province.
func (c *converter) keepSmallCountries(votes map[string]map[int64]float64) {
	count := map[int64]int{}
	for _, o := range c.provOwnerID {
		count[o]++
	}
	type cand struct {
		prov string
		v    float64
	}
	cands := map[int64][]cand{}
	for _, prov := range sortedKeys(votes) {
		for o, v := range votes[prov] {
			if o != eu5.Unowned && count[o] == 0 && v > 0 {
				cands[o] = append(cands[o], cand{prov, v})
			}
		}
	}
	ids := make([]int64, 0, len(cands))
	for o := range cands {
		ids = append(ids, o)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	given := map[string]bool{}
	kept := 0
	for _, o := range ids {
		cs := cands[o]
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].v > cs[j].v })
		for _, cd := range cs {
			prev := c.provOwnerID[cd.prov]
			if given[cd.prov] || (prev != eu5.Unowned && count[prev] <= 1) {
				continue
			}
			c.provOwnerID[cd.prov] = o
			count[prev]--
			count[o]++
			given[cd.prov] = true
			kept++
			break
		}
	}
	if kept > 0 {
		c.logf("%d small EU5 countries each keep the Victoria 3 province where they own the most land, so they are converted too.", kept)
	}
}

func (c *converter) provPeople(prov string) float64 {
	t := 0.0
	for _, v := range c.provPops[prov] {
		t += v
	}
	return t
}

// ---------- helpers ----------

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func argmax(m map[string]float64) string {
	best, bv := "", math.Inf(-1)
	for _, k := range sortedKeys(m) {
		if m[k] > bv {
			best, bv = k, m[k]
		}
	}
	return best
}

func prettify(key string) string {
	key = strings.TrimSuffix(key, "_province")
	key = strings.TrimSuffix(key, "_culture")
	parts := strings.Split(key, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
