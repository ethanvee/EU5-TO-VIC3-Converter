package convert

// Religious taboos from EU5 goods rules and from a CK3 save (TabooSource =
// eu5 | ck3). Ported from Damiaan's EU5toVic3 converter (version 15).
//
// With TabooSource = group (the default) nothing here is used: new religions
// get the taboos of their group in data/official/religion_group_map.txt only.

import (
	"eu5tovic3/ck3"
	"eu5tovic3/mapping"
	"eu5tovic3/pdx"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Taboos are the Victoria 3 taboos and unclothed portraits that EU5
// religions (by EU5 key) get on top of their group's taboos.
type Taboos struct {
	Goods     map[string][]string
	Unclothed map[string]bool
	FromCK3   int // religions that got something from the CK3 save
}

// eu5Religion is what the taboo rules read from an EU5 religion definition.
type eu5Religion struct {
	Key       string
	Group     string
	Demand    map[string]float64 // goods_demand_modifier
	Bans      map[string]bool    // ban_imports_of_<good>
	PopDemand map[string]float64 // global_<good>_pop_demand
}

// eu5ReligionDefs reads the goods rules of religions and religion groups from
// the EU5 game and mods (dirs are "in_game" folders, the game first, later
// ones win).
func eu5ReligionDefs(dirs []string) (map[string]*eu5Religion, map[string]map[string]float64) {
	defs := map[string]*eu5Religion{}
	groups := map[string]map[string]float64{}
	for _, root := range dirs {
		for _, f := range listTxt(filepath.Join(root, "common", "religions")) {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			for _, r := range pdx.Parse(b) {
				if !r.IsBlock {
					continue
				}
				key := strings.TrimPrefix(r.Key, "\ufeff")
				d := &eu5Religion{Key: key, Group: r.Str("group", ""), Demand: map[string]float64{}, Bans: map[string]bool{},
					PopDemand: map[string]float64{}}
				if gd := r.Get("goods_demand_modifier"); gd != nil {
					for _, x := range gd.Children {
						d.Demand[x.Key] = atofSafe(x.Value)
					}
				}
				if dm := r.Get("definition_modifier"); dm != nil {
					for _, x := range dm.Children {
						if g, ok := strings.CutPrefix(x.Key, "ban_imports_of_"); ok && x.Value == "yes" {
							d.Bans[g] = true
						}
						if strings.HasPrefix(x.Key, "global_") && strings.HasSuffix(x.Key, "_pop_demand") {
							g := strings.TrimSuffix(strings.TrimPrefix(x.Key, "global_"), "_pop_demand")
							d.PopDemand[g] = atofSafe(x.Value)
						}
					}
				}
				defs[key] = d
			}
		}
		for _, f := range listTxt(filepath.Join(root, "common", "religion_groups")) {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			for _, g := range pdx.Parse(b) {
				if !g.IsBlock {
					continue
				}
				m := map[string]float64{}
				if gd := g.Get("goods_demand_modifier"); gd != nil {
					for _, x := range gd.Children {
						m[x.Key] = atofSafe(x.Value)
					}
				}
				groups[strings.TrimPrefix(g.Key, "\ufeff")] = m
			}
		}
	}
	return defs, groups
}

// tabooRules says which EU5 good each Victoria 3 taboo follows and how low
// the demand for it must be (data/taboo_goods.txt; these are the defaults).
type tabooRules struct {
	Threshold float64
	Max       int               // at most this many taboos from EU5 goods rules per religion
	Source    map[string]string // Victoria 3 good -> EU5 good
}

// tabooPriority breaks ties when a religion has more taboos than Max: the
// goods Victoria 3 itself uses as taboos come first.
var tabooPriority = []string{"wine", "liquor", "clothes", "luxury_clothes", "luxury_furniture", "porcelain", "paper"}

func defaultTabooRules() tabooRules {
	// finished goods only: raw resources (meat, fish, fruit, cash crops,
	// silk) are not taken from EU5 goods rules
	return tabooRules{Threshold: 0.5, Max: 3, Source: map[string]string{"wine": "wine", "liquor": "liquor",
		"clothes": "cloth", "luxury_clothes": "fine_cloth", "luxury_furniture": "lacquerware",
		"porcelain": "porcelain", "paper": "paper"}}
}

func loadTabooRules(dataDir string) tabooRules {
	kv, err := mapping.LoadKV(filepath.Join(dataDir, "taboo_goods.txt"))
	if err != nil {
		return defaultTabooRules()
	}
	r := tabooRules{Threshold: 0.5, Max: 3, Source: map[string]string{}}
	for k, v := range kv {
		if k == "threshold" {
			if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f < 1 {
				r.Threshold = f
			}
			continue
		}
		if k == "max_taboos" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				r.Max = n
			}
			continue
		}
		if v3TabooGoods[k] && len(strings.Fields(v)) > 0 {
			r.Source[k] = strings.Fields(v)[0]
		}
	}
	if len(r.Source) == 0 {
		return defaultTabooRules()
	}
	return r
}

// demandFactors returns how much a pop of the religion buys of each EU5 good
// it has a rule for (1 = normal, 0 = shunned or banned).
func demandFactors(d *eu5Religion, groups map[string]map[string]float64) map[string]float64 {
	f := map[string]float64{}
	for g, v := range groups[d.Group] {
		f[g] = v
	}
	for g, v := range d.Demand {
		f[g] = v
	}
	for g, v := range d.PopDemand {
		if _, ok := f[g]; !ok {
			f[g] = 1
		}
		f[g] *= max(0, 1+v)
	}
	for g := range d.Bans {
		f[g] = 0
	}
	return f
}

// v3TabooGoods are the Victoria 3 goods that can be a taboo.
var v3TabooGoods = func() map[string]bool {
	m := map[string]bool{}
	for _, g := range strings.Fields("grain fish meat fruit groceries wine liquor tobacco opium tea coffee sugar clothes luxury_clothes fabric furniture luxury_furniture porcelain paper fine_art silk") {
		m[g] = true
	}
	return m
}()

var religionRef = regexp.MustCompile(`religion:([A-Za-z0-9_]+)`)

// extraTaboos returns taboos that EU5 religion definitions do not carry:
//   - data/religion_taboos.txt ("eu5_religion = good good ...");
//   - faiths whose characters go unclothed in EU5 (a mod's portrait modifiers
//     use the template no_clothes for them, as the CK3 converter does for the
//     Adamites): clothes are taboo.
func extraTaboos(dataDir string, eu5Dirs []string) (map[string][]string, map[string]bool) {
	out := map[string][]string{}
	unclothed := map[string]bool{}
	add := func(rel, good string) {
		if !v3TabooGoods[good] || slices.Contains(out[rel], good) {
			return
		}
		out[rel] = append(out[rel], good)
	}
	if kv, err := mapping.LoadKV(filepath.Join(dataDir, "religion_taboos.txt")); err == nil {
		for rel, goods := range kv {
			for _, g := range strings.Fields(goods) {
				add(rel, g)
			}
		}
	}
	for _, root := range eu5Dirs {
		dir := filepath.Join(filepath.Dir(root), "main_menu", "gfx", "portraits", "portrait_modifiers")
		for _, f := range listTxt(dir) {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			text := string(b)
			// top-level blocks
			depth, start := 0, 0
			for i := 0; i < len(text); i++ {
				switch text[i] {
				case '#':
					for i < len(text) && text[i] != '\n' {
						i++
					}
				case '{':
					if depth == 0 {
						start = i
					}
					depth++
				case '}':
					depth--
					if depth == 0 {
						block := text[start : i+1]
						if strings.Contains(block, "no_clothes") {
							for _, m := range religionRef.FindAllStringSubmatch(block, -1) {
								unclothed[m[1]] = true
								add(m[1], "clothes")
								add(m[1], "luxury_clothes")
							}
						}
					}
				}
			}
		}
	}
	return out, unclothed
}

// eu5Taboos returns the taboos of an EU5 religion, the goods that were near
// a taboo (above the threshold but below 1.5 x the threshold) and the goods
// left out because the religion had more than rules.Max.
func eu5Taboos(name string, d *eu5Religion, groups map[string]map[string]float64, extra map[string][]string, rules tabooRules) (taboos, near, dropped []string) {
	set := map[string]bool{}
	for _, t := range extra[name] {
		set[t] = true
	}
	if d == nil {
		return sortedSet(set), nil, nil
	}
	f := demandFactors(d, groups)
	nearSet := map[string]bool{}
	type cand struct {
		good string
		v    float64
		prio int
	}
	var cands []cand
	// goods in tabooPriority first, then the other goods of the data file
	order := []string{}
	for _, v3 := range tabooPriority {
		if _, ok := rules.Source[v3]; ok {
			order = append(order, v3)
		}
	}
	extraGoods := []string{}
	for v3 := range rules.Source {
		if !slices.Contains(tabooPriority, v3) {
			extraGoods = append(extraGoods, v3)
		}
	}
	sort.Strings(extraGoods)
	order = append(order, extraGoods...)
	for i, v3 := range order {
		v, ok := f[rules.Source[v3]]
		switch {
		case !ok:
		case v <= rules.Threshold+1e-9:
			cands = append(cands, cand{v3, v, i})
		case v < 1.5*rules.Threshold:
			nearSet[v3] = true
		}
	}
	// the strongest rules first (lowest demand), then the priority order
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].v != cands[j].v {
			return cands[i].v < cands[j].v
		}
		return cands[i].prio < cands[j].prio
	})
	for i, c := range cands {
		if rules.Max > 0 && i >= rules.Max {
			dropped = append(dropped, c.good)
			continue
		}
		set[c.good] = true
	}
	return sortedSet(set), sortedSet(nearSet), dropped
}

// safeTaboos never lets a taboo remove every good of a pop need.
func safeTaboos(t []string) []string {
	set := map[string]bool{}
	for _, x := range t {
		set[x] = true
	}
	if set["tea"] && set["coffee"] && set["wine"] {
		delete(set, "coffee") // luxury drinks need one good left
	}
	if set["liquor"] && set["wine"] && set["tobacco"] {
		delete(set, "tobacco") // intoxicants
	}
	if set["meat"] && set["fish"] && set["groceries"] {
		delete(set, "groceries")
	}
	if set["clothes"] && set["fabric"] {
		delete(set, "fabric") // basic clothing needs one good left
	}
	return sortedSet(set)
}

// LoadTaboos collects taboos from the EU5 religion definitions (goods demand,
// import bans), data/religion_taboos.txt and the unclothed portraits of EU5
// mods; with source "ck3" and a CK3 save also from the tenets and doctrines
// of the CK3 rites and faiths, through data/ck3_taboos.txt. EU5 religions made
// by the CK3 to EU5 converter are named ck3_<rite or faith tag>.
// eu5Dirs are "in_game" folders: the game first, then the mods (later ones win).
func LoadTaboos(dataDir string, eu5Dirs []string, source string, ck3Data *ck3.Data, logf func(string, ...any)) *Taboos {
	t := &Taboos{Goods: map[string][]string{}, Unclothed: map[string]bool{}}
	add := func(rel string, goods ...string) {
		for _, g := range goods {
			if v3TabooGoods[g] && !slices.Contains(t.Goods[rel], g) {
				t.Goods[rel] = append(t.Goods[rel], g)
			}
		}
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	defs, groups := eu5ReligionDefs(eu5Dirs)
	rules := loadTabooRules(dataDir)
	extra, unclothed := extraTaboos(dataDir, eu5Dirs)
	for rel := range unclothed {
		t.Unclothed[rel] = true
	}
	var nearNotes, gotNotes, dropNotes []string
	for _, name := range sortedKeys(defs) {
		taboos, near, dropped := eu5Taboos(name, defs[name], groups, nil, rules)
		add(name, taboos...)
		if len(taboos) > 0 {
			gotNotes = append(gotNotes, name+" ("+strings.Join(taboos, " ")+")")
		}
		if len(near) > 0 {
			nearNotes = append(nearNotes, name+" ("+strings.Join(near, " ")+")")
		}
		if len(dropped) > 0 {
			dropNotes = append(dropNotes, name+" ("+strings.Join(dropped, " ")+")")
		}
	}
	logf("Taboos: an EU5 good counts as taboo at a demand of %.2f or lower, at most %d per religion (data/taboo_goods.txt).", rules.Threshold, rules.Max)
	for _, x := range []struct {
		what  string
		notes []string
	}{{"taboos from EU5 goods rules", gotNotes}, {"left out (more than the maximum)", dropNotes},
		{"reduced demand that stays above the threshold (no taboo)", nearNotes}} {
		if len(x.notes) > 0 {
			logf("Taboos: %s: %s.", x.what, strings.Join(x.notes, ", "))
		}
	}
	for _, name := range sortedKeys(extra) {
		add(name, extra[name]...)
	}
	if source == "ck3" && ck3Data != nil {
		table, _ := mapping.LoadKV(filepath.Join(dataDir, "ck3_taboos.txt"))
		for _, tag := range sortedKeys(ck3Data.Rites) {
			r := ck3Data.Rites[tag]
			rel := "ck3_" + tag
			got := false
			for _, k := range append(append([]string{}, r.Tenets...), r.Doctrines...) {
				for _, g := range strings.Fields(table[k]) {
					if g == "unclothed" {
						t.Unclothed[rel] = true
					} else {
						add(rel, g)
					}
					got = true
				}
			}
			if got {
				t.FromCK3++
			}
		}
		logf("Taboos: read %d CK3 faiths and rites from the CK3 save (%s); %d have tenets or doctrines that give taboos (data/ck3_taboos.txt).",
			len(ck3Data.Rites), ck3Data.Date, t.FromCK3)
	}
	for rel := range t.Goods {
		t.Goods[rel] = safeTaboos(t.Goods[rel])
	}
	return t
}

func listTxt(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func atofSafe(s string) float64 {
	var v float64
	fmt.Sscan(s, &v)
	return v
}

// UnclothedFaiths returns the EU5 religions whose followers go unclothed
// (UnclothedPortraits = on): those a mod's portrait modifiers dress in
// no_clothes, as the CK3 converter does for the Adamites, and those
// data/religion_taboos.txt gives a clothes taboo.
func UnclothedFaiths(dataDir string, eu5Dirs []string) map[string]bool {
	extra, unclothed := extraTaboos(dataDir, eu5Dirs)
	for rel, goods := range extra {
		if slices.Contains(goods, "clothes") {
			unclothed[rel] = true
		}
	}
	return unclothed
}
