package convert

import (
	"path/filepath"
	"sort"
	"strings"

	"eu5tovic3/eu5"
	"eu5tovic3/mapping"
)

// EU5 location names -> Victoria 3 city names.
//
// Every Victoria 3 state has up to five named hubs on the map: the city, the
// port, the mine, the farm and the logging camp (localisation keys
// HUB_NAME_<STATE>_city and so on), each sitting on one province. A hub takes
// the name of the biggest EU5 location on its province (cities before towns
// before villages, then by population), as EU5 shows it: in the language of the owner's culture when EU5 has a name in that dialect
// or language (stockholm.danish_dialect ...), else the standard name. Two hubs
// of a state never get the same name and an EU5 location names one hub only: the
// next hub tries the other EU5 locations on its province, and keeps its
// Victoria 3 name if none is left. Cities are named first, then ports, farms,
// mines and logging camps.

var hubKinds = []string{"city", "port", "mine", "farm", "wood"}

// locationName is the name EU5 shows for a location owned by a country of the given culture.
func (c *converter) locationName(key string, cultureID int) string {
	if key == "" {
		return ""
	}
	if c.opt.Defs != nil {
		if cu := c.s.Cultures[cultureID]; cu != nil {
			if d := c.opt.Defs.Cultures[cu.Name]; d != nil {
				for _, lang := range []string{d.Dialect, d.Language} {
					if lang == "" {
						continue
					}
					if v := c.w.Names[key+"."+lang]; v != "" {
						return v
					}
				}
			}
		}
	}
	return c.w.Names[key]
}

// locationWeight ranks EU5 locations for naming a hub: cities before towns
// before villages, then by population.
func (c *converter) locationWeight(key string, loc map[string]*eu5.Location) float64 {
	l := loc[key]
	if l == nil {
		return 0
	}
	people := 0.0
	for _, v := range c.locPops[key] {
		people += v
	}
	r := strings.ToLower(l.Rank)
	switch {
	case strings.Contains(r, "city"):
		people += 3e9
	case strings.Contains(r, "town"):
		people += 2e9
	}
	return people + l.Development
}

// inhabited: wastelands, mountain ranges and lakes (no owner, no people) name no city.
func (c *converter) inhabited(key string, loc map[string]*eu5.Location) bool {
	l := loc[key]
	if l == nil {
		return false
	}
	if l.Owner != eu5.Unowned {
		return true
	}
	for _, v := range c.locPops[key] {
		if v > 0 {
			return true
		}
	}
	return false
}

func (c *converter) buildCityNames() {
	c.w.CityNames = map[string]string{}
	if strings.EqualFold(c.opt.CityNames, "vanilla") {
		return
	}
	byName := map[string]*eu5.Location{}
	for _, l := range c.s.Locations {
		if l.Name != "" {
			byName[l.Name] = l
		}
	}
	// candidates: the EU5 locations on the hub's province, from the area overlap and from the
	// hand-made ParadoxGameConverters links (which also list small cities like Paris or London
	// whose area is tiny next to their neighbours)
	official := map[string][]string{}
	if links, err := mapping.LoadLinks(filepath.Join(c.opt.DataDir, "official", "province_mappings.txt")); err == nil {
		for _, l := range links {
			for _, v := range l.Vals["vic3"] {
				official[strings.ToUpper(v)] = append(official[strings.ToUpper(v)], l.Vals["eu5"]...)
			}
		}
	}
	// the culture whose language names a location: its owner's primary culture,
	// or the location's own culture when it has no owner (or the setting says so)
	cultureFor := func(key string) int {
		l := byName[key]
		if l == nil {
			return -1
		}
		if !strings.EqualFold(c.opt.CityNames, "location") {
			if o := c.s.Countries[l.Owner]; o != nil {
				return o.PrimaryCulture
			}
		}
		return l.Culture
	}
	usedLoc := map[string]bool{}             // an EU5 location names one hub in the world
	usedName := map[string]map[string]bool{} // and a state never has two hubs of one name
	named, kept := 0, 0
	for _, kind := range hubKinds { // all cities first, then ports, farms ...
		for _, st := range c.g.StateOrder {
			s := c.g.States[st]
			if s == nil || s.Node == nil || len(c.w.Regions[st]) == 0 {
				continue
			}
			prov := strings.Trim(s.Node.Str(kind, ""), "\"")
			if prov == "" {
				continue
			}
			for _, p := range s.Provinces {
				if strings.EqualFold(p, prov) {
					prov = p
					break
				}
			}
			seen := map[string]bool{}
			var cands []string
			for _, ln := range c.pm.Links[prov] {
				if !seen[ln.Location] {
					seen[ln.Location] = true
					cands = append(cands, ln.Location)
				}
			}
			for _, l := range official[strings.ToUpper(prov)] {
				if !seen[l] {
					seen[l] = true
					cands = append(cands, l)
				}
			}
			sort.SliceStable(cands, func(i, j int) bool {
				return c.locationWeight(cands[i], byName) > c.locationWeight(cands[j], byName)
			})
			if usedName[st] == nil {
				usedName[st] = map[string]bool{}
			}
			name, from := "", ""
			for _, l := range cands {
				if usedLoc[l] || !c.inhabited(l, byName) {
					continue
				}
				n := c.locationName(l, cultureFor(l))
				if n != "" && !usedName[st][strings.ToLower(n)] {
					name, from = n, l
					break
				}
			}
			if name == "" {
				kept++
				continue
			}
			usedLoc[from] = true
			usedName[st][strings.ToLower(name)] = true
			c.w.CityNames["HUB_NAME_"+st+"_"+kind] = strings.ReplaceAll(name, "\"", "'")
			named++
		}
	}
	mode := "the owner's language"
	if strings.EqualFold(c.opt.CityNames, "location") {
		mode = "the language of each location's own culture"
	}
	c.logf("City names: %d Victoria 3 cities, ports, mines, farms and logging camps take the name of the biggest EU5 location on their province, in %s (%d keep their Victoria 3 name: no unused EU5 location left).", named, mode, kept)
}
