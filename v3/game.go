// Package v3 reads the Victoria 3 game files the converter builds on.
package v3

import (
	"eu5tovic3/pdx"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// State is a Victoria 3 state region.
type State struct {
	Name      string
	ID        int
	Provinces []string
	Node      *pdx.Node
	File      string // map_data/state_regions file it is defined in
}

// CountryDef is a country definition (common/country_definitions).
type CountryDef struct {
	Tag      string
	Type     string
	Cultures []string
	Node     *pdx.Node
}

// VanillaPop is one create_pop of the 1836 setup.
type VanillaPop struct {
	State, Owner, Culture, Religion string
	Size                            float64
}

// Building is one vanilla create_building, with the state and owner it is in.
type Building struct {
	State, Owner string
	Node         *pdx.Node
}

// Game is the subset of Victoria 3 the converter needs.
type Game struct {
	Dir             string // <install>/game
	States          map[string]*State
	StateOrder      []string
	ProvinceState   map[string]string
	Countries       map[string]*CountryDef
	CountryFiles    []string
	CountryFileTags map[string][]string
	VanillaPops     []VanillaPop
	VanillaOwner    map[string]string // province -> 1836 owner
	VanillaHomes    map[string][]string
	Buildings       []Building
	Cultures        map[string]string // culture -> default religion
	CultureHeritage map[string]string
	HeritageGroup   map[string]string // heritage -> its group, like heritage_group_european
	CultureNodes    map[string]*pdx.Node
	StrategicOf     map[string]string // state -> strategic region
	Seas            map[string]string // id of a sea region -> its name
	RankFiles       map[string]string // file name -> text of common/country_ranks
	techCache       *TechData
	Religions       map[string]*pdx.Node
	HistoryFiles    map[string][]string // history sub folder -> file names
	Regions         map[string]map[string]bool
}

func readScript(path string) []*pdx.Node {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return pdx.Parse(b)
}

func scriptFiles(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func eachFile(dir string, fn func(name string, nodes []*pdx.Node)) {
	for _, f := range scriptFiles(dir) {
		fn(f, readScript(filepath.Join(dir, f)))
	}
}

func unprefix(s string) string {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// Load reads the game from the Victoria 3 install folder.
func Load(install string, logf func(string, ...any)) (*Game, error) {
	dir := filepath.Join(install, "game")
	if _, err := os.Stat(filepath.Join(dir, "map_data", "state_regions")); err != nil {
		return nil, fmt.Errorf("Victoria 3 game files not found under %s", install)
	}
	g := &Game{Dir: dir, States: map[string]*State{}, ProvinceState: map[string]string{}, Countries: map[string]*CountryDef{},
		CountryFileTags: map[string][]string{}, VanillaOwner: map[string]string{}, VanillaHomes: map[string][]string{},
		Cultures: map[string]string{}, CultureHeritage: map[string]string{}, HeritageGroup: map[string]string{}, CultureNodes: map[string]*pdx.Node{}, Religions: map[string]*pdx.Node{},
		HistoryFiles: map[string][]string{}, Regions: map[string]map[string]bool{}, StrategicOf: map[string]string{}, Seas: map[string]string{}}
	common := filepath.Join(dir, "common")
	g.RankFiles = map[string]string{}
	for _, f := range scriptFiles(filepath.Join(common, "country_ranks")) {
		if b, err := os.ReadFile(filepath.Join(common, "country_ranks", f)); err == nil {
			g.RankFiles[f] = string(b)
		}
	}

	// state regions; of the seas only the names
	eachFile(filepath.Join(dir, "map_data", "state_regions"), func(f string, ns []*pdx.Node) {
		if strings.HasPrefix(f, "99_") {
			for _, n := range ns {
				g.Seas[n.Str("id", "")] = n.Key
			}
			return
		}
		for _, n := range ns {
			if !n.IsBlock || !strings.HasPrefix(n.Key, "STATE_") {
				continue
			}
			st := &State{Name: n.Key, ID: n.Int("id", 0), Node: n, File: f}
			for _, p := range n.ListOf("provinces") {
				p = normProv(p)
				st.Provinces = append(st.Provinces, p)
				g.ProvinceState[p] = n.Key
			}
			g.States[n.Key] = st
			g.StateOrder = append(g.StateOrder, n.Key)
		}
	})
	logf("Victoria 3: %d land states, %d land provinces.", len(g.States), len(g.ProvinceState))

	// country definitions
	cdDir := filepath.Join(common, "country_definitions")
	eachFile(cdDir, func(f string, ns []*pdx.Node) {
		g.CountryFiles = append(g.CountryFiles, f)
		for _, n := range ns {
			if !n.IsBlock || len(n.Key) != 3 {
				continue
			}
			g.Countries[n.Key] = &CountryDef{Tag: n.Key, Type: n.Str("country_type", "recognized"), Cultures: n.ListOf("cultures"), Node: n}
			g.CountryFileTags[f] = append(g.CountryFileTags[f], n.Key)
		}
	})

	// cultures and religions
	eachFile(filepath.Join(common, "cultures"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock && n.Key != "" {
				g.Cultures[n.Key] = n.Str("religion", "")
				g.CultureHeritage[n.Key] = n.Str("heritage", "")
				g.CultureNodes[n.Key] = n
			}
		}
	})
	eachFile(filepath.Join(common, "discrimination_traits"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock && strings.HasPrefix(n.Key, "heritage_") {
				g.HeritageGroup[n.Key] = n.Str("trait_group", "")
			}
		}
	})
	eachFile(filepath.Join(common, "religions"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock && n.Key != "" {
				g.Religions[n.Key] = n
			}
		}
	})
	logf("Victoria 3: %d country definitions, %d cultures, %d religions.", len(g.Countries), len(g.Cultures), len(g.Religions))

	// history: states (ownership, homelands)
	hist := filepath.Join(common, "history")
	if ents, err := os.ReadDir(hist); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				g.HistoryFiles[e.Name()] = scriptFiles(filepath.Join(hist, e.Name()))
			}
		}
	}
	eachFile(filepath.Join(hist, "states"), func(f string, ns []*pdx.Node) {
		for _, top := range ns {
			for _, s := range top.Children {
				st := unprefix(s.Key)
				for _, c := range s.Children {
					switch c.Key {
					case "create_state":
						owner := unprefix(c.Str("country", ""))
						for _, p := range c.ListOf("owned_provinces") {
							g.VanillaOwner[normProv(p)] = owner
						}
					case "add_homeland":
						g.VanillaHomes[st] = append(g.VanillaHomes[st], unprefix(c.Value))
					}
				}
			}
		}
	})
	// pops
	eachFile(filepath.Join(hist, "pops"), func(f string, ns []*pdx.Node) {
		for _, top := range ns {
			for _, s := range top.Children {
				st := unprefix(s.Key)
				for _, rs := range s.Children {
					owner := unprefix(rs.Key)
					for _, p := range rs.GetAll("create_pop") {
						g.VanillaPops = append(g.VanillaPops, VanillaPop{State: st, Owner: owner, Culture: p.Str("culture", ""),
							Religion: p.Str("religion", ""), Size: p.Float("size", 0)})
					}
				}
			}
		}
	})
	// buildings
	eachFile(filepath.Join(hist, "buildings"), func(f string, ns []*pdx.Node) {
		for _, top := range ns {
			for _, s := range top.Children {
				st := unprefix(s.Key)
				for _, rs := range s.Children {
					owner := unprefix(rs.Key)
					for _, b := range rs.GetAll("create_building") {
						g.Buildings = append(g.Buildings, Building{State: st, Owner: owner, Node: b})
					}
				}
			}
		}
	})
	logf("Victoria 3 vanilla setup: %d pops, %d buildings, %d owned provinces.", len(g.VanillaPops), len(g.Buildings), len(g.VanillaOwner))
	g.loadRegions()
	return g, nil
}

// normProv writes province ids as the game does: x + 6 upper-case hex digits.
func normProv(p string) string {
	p = strings.Trim(p, "\"")
	if len(p) == 7 && (p[0] == 'x' || p[0] == 'X') {
		return "x" + strings.ToUpper(p[1:])
	}
	return p
}

// loadRegions maps every state, strategic region and geographic region name
// (by key and by short_key) to the states it contains.
func (g *Game) loadRegions() {
	set := func(name string, states []string) {
		m := g.Regions[name]
		if m == nil {
			m = map[string]bool{}
			g.Regions[name] = m
		}
		for _, s := range states {
			m[s] = true
		}
	}
	for st := range g.States {
		set(st, []string{st})
	}
	common := filepath.Join(g.Dir, "common")
	strategic := map[string][]string{}
	eachFile(filepath.Join(common, "strategic_regions"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if n.IsBlock {
				strategic[n.Key] = n.ListOf("states")
				set(n.Key, strategic[n.Key])
				for _, st := range strategic[n.Key] {
					g.StrategicOf[st] = n.Key
				}
			}
		}
	})
	eachFile(filepath.Join(common, "geographic_regions"), func(f string, ns []*pdx.Node) {
		for _, n := range ns {
			if !n.IsBlock {
				continue
			}
			var states []string
			states = append(states, n.ListOf("state_regions")...)
			for _, sr := range n.ListOf("strategic_regions") {
				states = append(states, strategic[unprefix(sr)]...)
			}
			set(n.Key, states)
			if sk := n.Str("short_key", ""); sk != "" {
				set(sk, states)
			}
		}
	})
}

// InRegion tells whether a state lies in the named region (state, strategic or geographic region).
func (g *Game) InRegion(state, region string) bool { return g.Regions[region][state] }

// VanillaForces counts the battalions and ships of the 1836 history
// (common/history/military_formations), a block without a count being one.
func (g *Game) VanillaForces() (battalions, ships int) {
	var walk func(n *pdx.Node)
	walk = func(n *pdx.Node) {
		for _, ch := range n.Children {
			if !ch.IsBlock {
				continue
			}
			switch ch.Key {
			case "combat_unit":
				battalions += ch.Int("count", 1)
			case "ship", "create_ship":
				ships += ch.Int("count", 1)
			default:
				walk(ch)
			}
		}
	}
	eachFile(filepath.Join(g.Dir, "common", "history", "military_formations"), func(f string, ns []*pdx.Node) {
		walk(&pdx.Node{IsBlock: true, Children: ns})
	})
	return
}
