package eu5

import (
	"eu5tovic3/pdx"
	"fmt"
	"sort"
	"strconv"
)

// Pop is one EU5 population group. Size is in thousands of people.
type Pop struct {
	Type     string
	Culture  int
	Religion int
	Size     float64
	Literacy float64
}

// Unowned marks a location without owner. Country id 0 is a real country in EU5 saves.
const Unowned int64 = -1

// Location is one EU5 map location.
type Location struct {
	ID          int
	Name        string
	Owner       int64
	Controller  int64
	Culture     int
	Religion    int
	Development float64
	Prosperity  float64
	Rank        string
	RawMaterial string  // the goods the location's RGO produces
	TaxBase     float64 // EU5 tax base (the taxable wealth of the location)
	PossibleTax float64 // possible_tax: the tax base without control (-1 = not in the save)
	Control     float64 // EU5 control, -1 = not in the save
	FirstOwned  string  // date of the first owner in ownership_history ("" = never owned)
	Province    int64   // EU5 province the location belongs to (0 = unknown)
	PopIDs      []int64
	Cores       []int64
}

// taxKeys are the location fields that may hold the tax base, best first.
var taxKeys = []string{"tax_base", "tax", "taxable_wealth", "wealth"}

// Building is one EU5 building (building_manager database).
type Building struct {
	Type     string
	Level    int
	Location int
	Owner    int64
}

// Country is one EU5 country that exists at the save date.
type Country struct {
	ID              int64
	Tag             string // definition / flag tag
	NameKey         string
	NameBase        string // rebels: the country or place they are named after
	Flag            string
	Color, Color2   [3]int
	HasColor        bool
	Capital         int
	PrimaryCulture  int
	PrimaryReligion int
	Accepted        []int
	Tolerated       []int
	Government      string
	HeirSelection   string // how the next ruler is chosen (heir_selection): cognatic_primogeniture, republic_4_year_terms...
	Laws            map[string]string
	Owned           []int
	Cores           []int
	Advances        int
	GreatPower      bool
	GreatPowerRank  int
	GreatPowerScore float64 // great_power_points (EU5 needs 40 to be a great power)
	EconomicBase    float64 // latest historical_economical_base: wealth and population regardless of control (0 = not in the save)
	ExpectedArmy    float64 // expected_army_size: thousands of men EU5 expects the country to field
	MaxManpower     float64 // max_manpower, thousands of men
	Population      float64
	Type            string // country_type
	CustomName      string // name the player typed in when renaming the country
	Rank            string // rank_county, rank_duchy, rank_kingdom, rank_empire (latest in country_rank_history)
	Reforms         []string
	Privileges      []string
	Values          map[string]float64 // societal values, -100..100 (EU5 writes them with decimals; -999 = does not apply)
	ScorePlace      int
	AdvanceList     []string // researched advances
	// government: the ruler, heir and consort (character ids, 0 = none)
	Ruler, Heir, Consort int64
	// estates (estate_manager, last month): taxable income and taxes paid per estate type
	EstateTaxable, EstateTaxPaid map[string]float64
	// EstateGold is each estate's gold (estate_manager); with TaxIncome
	// (last_months_tax_income) it gives the estates' wealth bonus to power.
	EstateGold map[string]float64
	TaxIncome  float64
	// TradeValue is monthly_trade_value: with TaxIncome it scales the
	// burghers' trade_vs_tax power bonus.
	TradeValue float64
	// GovPower is the government power: legitimacy for monarchies.
	GovPower         float64
	ParliamentType   string
	ReligiousAspects []string
	// TimedModifiers are the static modifiers the country has for a while
	// (timed_modifiers), with their size.
	TimedModifiers map[string]float64
	// Variables are the names of the country's script variables and flags.
	Variables map[string]bool
}

// objects reads { { date=... object=x } ... } lists (reforms, privileges).
func objects(n *pdx.Node) []string {
	var out []string
	for _, c := range n.Kids() {
		if c.IsBlock {
			if o := c.Str("object", ""); o != "" {
				out = append(out, o)
			}
		} else if c.Key == "object" {
			out = append(out, c.Value)
		} else if c.Key == "" && c.Value != "" {
			out = append(out, c.Value)
		}
	}
	return out
}

// countryName reads country_name, a plain key or a block for formed and renamed countries:
// { name=x override_name=y key={ Custom_Name="..." } }. Rebels are named after
// the country they fight: { name=revolutionary_rebel_country bases={ Base=PRO } }
// is "Provencal Revolutionaries"; base is that country (or place).
func countryName(n *pdx.Node) (key, custom, base string) {
	cn := n.Get("country_name")
	if cn == nil {
		return "", "", ""
	}
	if !cn.IsBlock {
		return cn.Value, "", ""
	}
	key = cn.Str("name", "")
	if o := cn.Get("override_name"); o != nil && !o.IsBlock && o.Value != "" {
		key = o.Value
	}
	custom = cn.Get("key").Str("Custom_Name", "")
	return key, custom, cn.Get("bases").Str("Base", "")
}

type Culture struct {
	ID    int
	Name  string // its definition in common/cultures
	Color [3]int
	// Group is the culture group this culture unified ("Unify culture group"),
	// else empty. It is called after the group; Name is the definition of the
	// culture that unified it, which lives on beside it.
	Group string
}

type Religion struct {
	ID    int
	Name  string
	Group string
}

// Relation is a diplomatic link between two countries.
type Relation struct {
	First, Second int64
	Kind          string // dependency subject type, "alliance", "royal_marriage" or a one-way relation (guarantee, military_access ...)
}

// Save is the subset of an EU5 save that the converter uses.
type Save struct {
	Date      string
	Version   string
	Name      string
	Locations map[int]*Location
	LocByName map[string]*Location
	Pops      map[int64]*Pop
	Countries map[int64]*Country
	Cultures  map[int]*Culture
	Religions map[int]*Religion
	Subjects  []Relation
	Alliances []Relation
	Buildings []Building
	Trades    []Trade // trade.go
	// LocationKeys are the field names seen in location blocks (for diagnosis).
	LocationKeys []string
	// TaxKey is the location field the tax base was read from ("" = none found).
	TaxKey string
	Roads  []Road
	// armies, fleets and people
	Subunits []Subunit
	// ProvinceLevies: EU5 province -> country -> the most levies it can raise
	// there (army_levies max, thousands of men)
	ProvinceLevies map[int64]map[int64]float64
	Characters     map[int64]*Character
	Dynasties      map[int64]string
	Rivals         [][2]int64
	Truces         []Truce
	Organizations  []Organization
	Canals         []Canal
	Marriages      []Relation // royal marriages
	OneWay         []Relation // what the first country gives the second
	Views          []View
	// RoadInfo says what was found of the road network (for the log).
	RoadInfo string
	// Player is the EU5 id of the country the player played (-1 = none, e.g. observer).
	Player     int64
	PlayerName string // player_country_name from the metadata
}

func atoi64(s string) int64 { v, _ := strconv.ParseInt(s, 10, 64); return v }
func atoi(s string) int     { v, _ := strconv.Atoi(s); return v }
func atof(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }

func color3(n *pdx.Node) ([3]int, bool) {
	var c [3]int
	v := n.Values()
	if len(v) < 3 {
		return c, false
	}
	for i := 0; i < 3; i++ {
		c[i] = atoi(v[i])
	}
	return c, true
}

// Load parses the melted save text.
func Load(b []byte, logf func(string, ...any)) (*Save, error) {
	idx := pdx.IndexTopLevel(b)
	s := &Save{
		Locations: map[int]*Location{}, LocByName: map[string]*Location{},
		Pops: map[int64]*Pop{}, Countries: map[int64]*Country{}, Characters: map[int64]*Character{}, Dynasties: map[int64]string{},
		Cultures: map[int]*Culture{}, Religions: map[int]*Religion{},
	}
	metaSp, ok := idx["metadata"]
	if !ok {
		return nil, fmt.Errorf("save has no metadata block - is this an EU5 save?")
	}
	meta := pdx.ParseSpan(b, metaSp)
	s.Date = meta.Str("date", "?")
	s.Version = meta.Str("version", "?")
	s.Name = meta.Str("playthrough_name", "")
	s.PlayerName = meta.Str("player_country_name", "")
	s.Player = -1
	if sp, ok := idx["played_country"]; ok {
		if v := pdx.ParseSpan(b, sp).Str("country", ""); v != "" {
			s.Player = atoi64(v)
		}
	}
	locNames := meta.Get("compatibility").ListOf("locations")
	if len(locNames) == 0 {
		return nil, fmt.Errorf("save metadata has no location list")
	}
	logf("Save date %s, game version %s, %d locations.", s.Date, s.Version, len(locNames))

	// cultures
	if sp, ok := idx["culture_manager"]; ok {
		if dsp, ok := pdx.FindChildSpan(b, sp, "database"); ok {
			pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
				if !n.IsBlock {
					return
				}
				c := &Culture{ID: atoi(k), Name: n.Str("culture_definition", n.Str("name", "")), Group: n.Str("merged_culture_group", "")}
				c.Color, _ = color3(n.Get("color"))
				s.Cultures[c.ID] = c
			})
		}
	}
	// religions
	if sp, ok := idx["religion_manager"]; ok {
		if dsp, ok := pdx.FindChildSpan(b, sp, "database"); ok {
			pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
				if !n.IsBlock {
					return
				}
				r := &Religion{ID: atoi(k), Name: n.Str("definition", n.Str("key", n.Str("name", ""))), Group: n.Str("group", "")}
				s.Religions[r.ID] = r
			})
		}
	}
	logf("Read %d cultures and %d religions.", len(s.Cultures), len(s.Religions))

	// pops
	if sp, ok := idx["population"]; ok {
		if dsp, ok := pdx.FindChildSpan(b, sp, "database"); ok {
			pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
				if !n.IsBlock {
					return
				}
				s.Pops[atoi64(k)] = &Pop{
					Type: n.Str("type", ""), Culture: n.Int("culture", -1), Religion: n.Int("religion", -1),
					Size: n.Float("size", 0), Literacy: n.Float("literacy", 0),
				}
			})
		}
	}
	logf("Read %d pops.", len(s.Pops))

	// locations
	seenKey := map[string]bool{}
	if sp, ok := idx["locations"]; ok {
		if lsp, ok := pdx.FindChildSpan(b, sp, "locations"); ok {
			pdx.ForEachEntry(b, lsp, func(k string, n *pdx.Node) {
				if !n.IsBlock {
					return
				}
				id := atoi(k)
				l := &Location{ID: id, Owner: atoi64(n.Str("owner", "-1")), Controller: atoi64(n.Str("controller", "-1")),
					Culture: n.Int("culture", -1), Religion: n.Int("religion", -1),
					Development: n.Float("development", 0), Prosperity: n.Float("prosperity", 0), Rank: n.Str("rank", ""),
					RawMaterial: n.Str("raw_material", ""), Control: n.Float("control", -1)}
				if id-1 >= 0 && id-1 < len(locNames) {
					l.Name = locNames[id-1]
				}
				for _, c := range n.ListOf("cores") {
					l.Cores = append(l.Cores, atoi64(c))
				}
				if pop := n.Get("population"); pop != nil {
					for _, p := range pop.ListOf("pops") {
						l.PopIDs = append(l.PopIDs, atoi64(p))
					}
				}
				l.PossibleTax = n.Float("possible_tax", -1)
				l.Province = atoi64(n.Str("province", "0"))
				if oh := n.Get("ownership_history"); oh != nil {
					for _, e := range oh.Children {
						if e.IsBlock {
							l.FirstOwned = e.Str("date", "")
							break
						}
					}
				}
				for _, k := range taxKeys {
					if v := n.Float(k, -1); v >= 0 {
						l.TaxBase = v
						if s.TaxKey == "" {
							s.TaxKey = k
						}
						break
					}
				}
				if len(s.Locations) < 300 {
					for _, ch := range n.Children {
						if ch.Key != "" && !seenKey[ch.Key] {
							seenKey[ch.Key] = true
							s.LocationKeys = append(s.LocationKeys, ch.Key)
						}
					}
				}
				s.Locations[id] = l
				if l.Name != "" {
					s.LocByName[l.Name] = l
				}
			})
		}
	}
	logf("Read %d locations.", len(s.Locations))

	// buildings
	if sp, ok := idx["building_manager"]; ok {
		if dsp, ok := pdx.FindChildSpan(b, sp, "database"); ok {
			pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
				if !n.IsBlock {
					return // demolished buildings leave "123=none" behind
				}
				t := n.Str("type", "")
				if t == "" {
					return
				}
				s.Buildings = append(s.Buildings, Building{Type: t, Level: n.Int("level", 1),
					Location: n.Int("location", -1), Owner: atoi64(n.Str("owner", "-1"))})
			})
		}
	}
	if len(s.Buildings) > 0 {
		logf("Read %d buildings.", len(s.Buildings))
	}
	s.readRoads(b, idx)
	logf("Roads: %s.", s.RoadInfo)
	s.readTrades(b, idx)

	// countries
	if sp, ok := idx["countries"]; ok {
		if dsp, ok := pdx.FindChildSpan(b, sp, "database"); ok {
			pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
				if !n.IsBlock {
					return
				}
				owned := n.ListOf("owned_locations")
				if len(owned) == 0 {
					return
				}
				nameKey, custom, base := countryName(n)
				c := &Country{ID: atoi64(k), Tag: n.Str("definition", n.Str("flag", "")), NameKey: nameKey, CustomName: custom, NameBase: base,
					Flag: n.Str("flag", ""), Capital: n.Int("capital", -1), PrimaryCulture: n.Int("primary_culture", -1),
					PrimaryReligion: n.Int("primary_religion", -1), Type: n.Str("country_type", ""),
					GreatPower: n.Str("great_power", "no") == "yes", GreatPowerRank: n.Int("great_power_rank", 0), GreatPowerScore: n.Float("great_power_points", 0),
					Population: n.Float("last_months_population", 0), Laws: map[string]string{}}
				if c.Tag == "" {
					c.Tag = c.NameKey
				}
				c.ExpectedArmy = n.Float("expected_army_size", 0)
				c.MaxManpower = n.Float("max_manpower", 0)
				if v := n.Get("historical_economical_base").Values(); len(v) > 0 {
					c.EconomicBase, _ = strconv.ParseFloat(v[len(v)-1], 64)
				}
				c.Color, c.HasColor = color3(n.Get("color"))
				c.Color2, _ = color3(n.Get("color2"))
				for _, a := range n.ListOf("accepted_cultures") {
					c.Accepted = append(c.Accepted, atoi(a))
				}
				for _, o := range owned {
					c.Owned = append(c.Owned, atoi(o))
				}
				for _, o := range n.ListOf("core_locations") {
					c.Cores = append(c.Cores, atoi(o))
				}
				for _, a := range n.ListOf("tolerated_cultures") {
					c.Tolerated = append(c.Tolerated, atoi(a))
				}
				if g := n.Get("government"); g != nil {
					c.Government, c.HeirSelection = g.Str("type", ""), g.Str("heir_selection", "")
					c.Ruler, c.Heir, c.Consort = atoi64(g.Str("ruler", "0")), atoi64(g.Str("heir", "0")), atoi64(g.Str("consort", "0"))
					if il := g.Get("implemented_laws"); il != nil {
						for _, law := range il.Children {
							// law = { law = X ... } or law = { object = X }
							c.Laws[law.Key] = law.Str("law", law.Str("object", ""))
						}
					}
				}
				for _, a := range n.Get("researched_advances").Kids() {
					if a.Key != "" && a.Value == "yes" {
						c.AdvanceList = append(c.AdvanceList, a.Key)
					} else if a.Key == "" && a.Value != "" {
						c.AdvanceList = append(c.AdvanceList, a.Value)
					}
				}
				c.Advances = len(c.AdvanceList)
				for _, r := range n.Get("country_rank_history").Kids() {
					if v := r.Str("country_rank", ""); v != "" {
						c.Rank = v
					}
				}
				if v := n.Str("country_rank", ""); v != "" && c.Rank == "" {
					c.Rank = v
				}
				c.ScorePlace = n.Get("score").Int("score_place", 0)
				c.TaxIncome = n.Float("last_months_tax_income", 0)
				c.TradeValue = n.Float("monthly_trade_value", 0)
				c.ReligiousAspects = n.ListOf("religious_aspects")
				for _, tm := range n.Get("timed_modifiers").Get("timed_modifiers").Kids() {
					if m := tm.Str("modifier", ""); m != "" {
						if c.TimedModifiers == nil {
							c.TimedModifiers = map[string]float64{}
						}
						c.TimedModifiers[m] += tm.Float("size", 1)
					}
				}
				for _, v := range n.Get("variables").Get("data").Kids() {
					if f := v.Str("flag", ""); f != "" {
						if c.Variables == nil {
							c.Variables = map[string]bool{}
						}
						c.Variables[f] = true
					}
				}
				if g := n.Get("government"); g != nil {
					c.GovPower = g.Float("government_power", 0)
					c.ParliamentType = g.Get("parliament").Str("parliament_type", "")
					c.Reforms = objects(g.Get("implemented_reforms"))
					c.Privileges = objects(g.Get("implemented_privileges"))
					c.Values = map[string]float64{}
					for _, v := range g.Get("societal_values").Kids() {
						if v.Key != "" {
							c.Values[v.Key] = atof(v.Value)
						}
					}
				}
				s.Countries[c.ID] = c
			})
		}
	}
	logf("Read %d living countries.", len(s.Countries))
	if n := s.readEstates(b, idx); n > 0 {
		logf("Read %d estates.", n)
	}

	// diplomacy
	if sp, ok := idx["diplomacy_manager"]; ok {
		pdx.ForEachEntry(b, sp, func(k string, n *pdx.Node) {
			if id, err := strconv.ParseInt(k, 10, 64); err == nil {
				s.readCountryDiplomacy(id, n)
				s.readViews(id, n)
				return
			}
			switch k {
			case "dependency", "scripted_mutual", "scripted_oneway", "royal_marriage":
			default:
				return
			}
			first, second := atoi64(n.Str("first", "0")), atoi64(n.Str("second", "0"))
			kind := ""
			if nt := n.Get("named_targets"); nt != nil {
				for _, t := range nt.Children {
					if tg := t.Get("target"); tg != nil {
						kind = tg.Str("object", kind)
					}
				}
			}
			switch {
			case k == "dependency":
				s.Subjects = append(s.Subjects, Relation{first, second, kind})
			case k == "royal_marriage":
				s.Marriages = append(s.Marriages, Relation{first, second, k})
			case k == "scripted_oneway":
				s.OneWay = append(s.OneWay, Relation{first, second, kind})
			case kind == "alliance":
				s.Alliances = append(s.Alliances, Relation{first, second, kind})
			}
		})
	}
	logf("Read %d subject relations, %d alliances, %d rivalries and %d truces.", len(s.Subjects), len(s.Alliances), len(s.Rivals), len(s.Truces))
	s.readOrganizations(b, idx)
	s.readCanals(b, idx)
	s.readForces(b, idx)
	s.readProvinceLevies(b, idx)
	s.readCharacters(b, idx)
	logf("Read %d regiments and ships, %d living characters and %d dynasties.", len(s.Subunits), len(s.Characters), len(s.Dynasties))
	return s, nil
}

// SortedCountryIDs returns country ids sorted by population (largest first).
func (s *Save) SortedCountryIDs() []int64 {
	ids := make([]int64, 0, len(s.Countries))
	for id := range s.Countries {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := s.Countries[ids[i]], s.Countries[ids[j]]
		if a.Population != b.Population {
			return a.Population > b.Population
		}
		return a.ID < b.ID
	})
	return ids
}
