package eu5

import (
	"eu5tovic3/pdx"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// CultureDef is an EU5 culture definition (in_game/common/cultures).
type CultureDef struct {
	Name     string
	Dialect  string             // the culture's "language" key: a dialect or a language
	Language string             // the language that dialect belongs to (or Dialect itself)
	Groups   []string           // culture_groups
	Demand   map[string]float64 // goods_demand_modifier (EU5 good -> demand multiplier)
	// FromCK3: made by the CK3 to EU5 converter, which gives whole groups of
	// cultures one language (every Italian culture speaks Sicilian)
	FromCK3 bool
}

// ck3CultureFile is the file the CK3 to EU5 converter writes its cultures to.
const ck3CultureFile = "00_converted_cultures.txt"

// ReligionDef is an EU5 religion definition (in_game/common/religions).
type ReligionDef struct {
	Name  string
	Group string
	Color [3]int
}

// AdvanceDef is an EU5 advance: its age (1 = traditions ... 6 = revolutions) and
// track: "mil" (war), "dip" (economy) or "adm" (everything else, society).
type AdvanceDef struct {
	Age      int
	Category string
	// Goods: it helps to make goods (a production method, more output, larger
	// raw material gathering, roads); Buildings are the types it unlocks.
	Goods     bool
	Buildings []string
}

// Defs are the EU5 game definitions the converter needs, with mods layered on top.
type Defs struct {
	Cultures  map[string]*CultureDef
	Religions map[string]*ReligionDef
	Advances  map[string]*AdvanceDef
	// UnitCategory is each unit type's category (army_light_infantry, navy_heavy_ship, ...),
	// following copy_from (in_game/common/unit_types).
	UnitCategory map[string]string
	// Buildings are the building types (in_game/common/building_types).
	Buildings map[string]*BuildingDef
	// EstatePower is what decides estate power (estatepower.go).
	EstatePower *EstatePowerDefs
}

var ageRe = regexp.MustCompile(`age_(\d+)`)

// categorizeKey says whether an advance effect smells of war or of the economy
// (same rules as the ParadoxGameConverters EU5ToVic3 AdvanceLoader).
func categorizeKey(key string) string {
	for _, p := range []string{"unlock_unit", "unlock_levy", "army_", "navy_", "naval_", "land_", "fort_", "siege", "discipline", "global_manpower", "global_sailors"} {
		if strings.HasPrefix(key, p) {
			return "mil"
		}
	}
	for _, f := range []string{"morale", "regiment", "_ship", "artillery", "infantry", "cavalry", "flagship"} {
		if strings.Contains(key, f) {
			return "mil"
		}
	}
	for _, p := range []string{"unlock_building", "unlock_production_method", "unlock_road", "global_production"} {
		if strings.HasPrefix(key, p) {
			return "dip"
		}
	}
	for _, f := range []string{"trade", "merchant", "export", "build", "food", "prosperity", "development", "goods", "raw_material", "market", "_output", "_input"} {
		if strings.Contains(key, f) {
			return "dip"
		}
	}
	return ""
}

// makesGoods says whether an advance effect helps to make goods.
func makesGoods(key string) bool {
	switch key {
	case "unlock_production_method", "unlock_road_type", "global_production_efficiency", "possible_industry_promotions", "global_monthly_food_modifier":
		return true
	}
	return strings.HasSuffix(key, "_output_modifier") || strings.HasPrefix(key, "global_max_rgo_size") || strings.HasPrefix(key, "raw_material")
}

func advanceDef(n *pdx.Node) *AdvanceDef {
	a := &AdvanceDef{Age: 1, Category: "adm"}
	for _, c := range n.Children {
		if c.Key == "unlock_building" {
			a.Buildings = append(a.Buildings, c.Value)
		} else if makesGoods(c.Key) {
			a.Goods = true
		}
	}
	if m := ageRe.FindStringSubmatch(n.Str("age", "")); m != nil {
		if v, err := strconv.Atoi(m[1]); err == nil && v >= 1 {
			a.Age = v
		}
	}
	if f := n.Str("for", ""); f == "adm" || f == "dip" || f == "mil" {
		a.Category = f
		return a
	}
	votes := map[string]int{}
	var walk func(ns []*pdx.Node)
	walk = func(ns []*pdx.Node) {
		for _, c := range ns {
			if c.Key != "" {
				if cat := categorizeKey(c.Key); cat != "" {
					votes[cat]++
				}
			}
		}
	}
	walk(n.Children)
	if votes["mil"]+votes["dip"] > 0 {
		if votes["mil"] >= votes["dip"] {
			a.Category = "mil"
		} else {
			a.Category = "dip"
		}
	}
	return a
}

// walkScript calls fn for every .txt file under dir (sorted, as the game loads them).
func walkScript(dir string, fn func(nodes []*pdx.Node)) {
	walkScriptFiles(dir, func(_ string, nodes []*pdx.Node) { fn(nodes) })
}

// walkScriptFiles is walkScript with the name of each file.
func walkScriptFiles(dir string, fn func(file string, nodes []*pdx.Node)) {
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".txt") {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil {
			fn(d.Name(), pdx.Parse(b))
		}
		return nil
	})
}

// LoadDefs reads cultures, languages and religions from EU5 (gameDir = <EU5>/game)
// and the given mod folders (later ones win).
func LoadDefs(gameDir string, modDirs []string) *Defs {
	d := &Defs{Cultures: map[string]*CultureDef{}, Religions: map[string]*ReligionDef{}, Advances: map[string]*AdvanceDef{}, UnitCategory: map[string]string{}}
	copyFrom := map[string]string{}
	roots := append([]string{gameDir}, reverse(modDirs)...)
	dialectLang := map[string]string{}
	for _, r := range roots {
		walkScript(filepath.Join(r, "in_game", "common", "languages"), func(ns []*pdx.Node) {
			for _, n := range ns {
				if !n.IsBlock {
					continue
				}
				dialectLang[n.Key] = n.Key
				for _, dl := range n.Get("dialects").Kids() {
					if dl.Key != "" {
						dialectLang[dl.Key] = n.Key
					}
				}
			}
		})
	}
	for _, r := range roots {
		walkScriptFiles(filepath.Join(r, "in_game", "common", "cultures"), func(file string, ns []*pdx.Node) {
			for _, n := range ns {
				if !n.IsBlock || n.Key == "" {
					continue
				}
				c := &CultureDef{Name: n.Key, Dialect: n.Str("language", ""), Groups: n.ListOf("culture_groups"), FromCK3: strings.EqualFold(file, ck3CultureFile)}
				if gd := n.Get("goods_demand_modifier"); gd != nil {
					c.Demand = map[string]float64{}
					for _, x := range gd.Children {
						if f, err := strconv.ParseFloat(x.Value, 64); err == nil && !x.IsBlock {
							c.Demand[x.Key] = f
						}
					}
				}
				c.Language = dialectLang[c.Dialect]
				if c.Language == "" {
					c.Language = c.Dialect
				}
				d.Cultures[n.Key] = c
			}
		})
		walkScript(filepath.Join(r, "in_game", "common", "advances"), func(ns []*pdx.Node) {
			for _, n := range ns {
				if n.IsBlock && n.Key != "" {
					d.Advances[n.Key] = advanceDef(n)
				}
			}
		})
		walkScript(filepath.Join(r, "in_game", "common", "unit_types"), func(ns []*pdx.Node) {
			for _, n := range ns {
				if !n.IsBlock || n.Key == "" {
					continue
				}
				// a mod overrides a type whole
				delete(d.UnitCategory, n.Key)
				delete(copyFrom, n.Key)
				if c := n.Str("category", ""); c != "" {
					d.UnitCategory[n.Key] = c
				} else if f := n.Str("copy_from", ""); f != "" {
					copyFrom[n.Key] = f
				}
			}
		})
		walkScript(filepath.Join(r, "in_game", "common", "religions"), func(ns []*pdx.Node) {
			for _, n := range ns {
				if !n.IsBlock || n.Key == "" {
					continue
				}
				rd := &ReligionDef{Name: n.Key, Group: n.Str("group", "")}
				if c := n.Get("color"); c != nil && len(c.Values()) >= 3 {
					rd.Color, _ = color3(c)
				}
				d.Religions[n.Key] = rd
			}
		})
	}
	d.Buildings = loadBuildingDefs(roots)
	d.EstatePower = loadEstatePower(roots)
	for t := range copyFrom {
		cur := t
		for i := 0; i < 20 && d.UnitCategory[t] == ""; i++ {
			if c := d.UnitCategory[cur]; c != "" {
				d.UnitCategory[t] = c
				break
			}
			next, ok := copyFrom[cur]
			if !ok {
				break
			}
			cur = next
		}
	}
	return d
}

func reverse(s []string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[len(s)-1-i] = v
	}
	return out
}
