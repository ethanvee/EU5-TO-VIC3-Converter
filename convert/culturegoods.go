package convert

// Culture obsessions from EU5 goods demand (CultureGoods = new). Ported from
// Damiaan's EU5toVic3 converter (version 15).

import (
	"eu5tovic3/mapping"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// obsessionRules says which EU5 good each Victoria 3 obsession follows and
// how high the EU5 culture demand for it must be (data/culture_goods.txt).
type obsessionRules struct {
	Threshold float64
	Source    map[string]string // Victoria 3 good -> EU5 good
}

func defaultObsessionRules() obsessionRules {
	return obsessionRules{Threshold: 1.5, Source: map[string]string{"tea": "tea", "coffee": "coffee",
		"tobacco": "tobacco", "wine": "wine", "liquor": "liquor", "meat": "livestock", "fish": "fish",
		"fruit": "fruit", "sugar": "sugar", "opium": "opium", "porcelain": "porcelain",
		"luxury_clothes": "fine_cloth", "luxury_furniture": "lacquerware"}}
}

func loadObsessionRules(dataDir string) obsessionRules {
	kv, err := mapping.LoadKV(filepath.Join(dataDir, "culture_goods.txt"))
	if err != nil {
		return defaultObsessionRules()
	}
	r := obsessionRules{Threshold: 1.5, Source: map[string]string{}}
	for k, v := range kv {
		if k == "threshold" {
			if f, err := strconv.ParseFloat(v, 64); err == nil && f > 1 {
				r.Threshold = f
			}
			continue
		}
		if f := strings.Fields(v); len(f) > 0 {
			r.Source[k] = f[0]
		}
	}
	if len(r.Source) == 0 {
		return defaultObsessionRules()
	}
	return r
}

// MaxObsessions is Victoria 3's MAX_NUM_OBSESSIONS.
const MaxObsessions = 3

// eu5Obsessions returns the Victoria 3 goods an EU5 culture's goods demand
// makes an obsession of, highest demand first.
func eu5Obsessions(demand map[string]float64, rules obsessionRules) []string {
	type gv struct {
		good string
		v    float64
	}
	var list []gv
	for v3, eu := range rules.Source {
		if v, ok := demand[eu]; ok && v >= rules.Threshold-1e-9 {
			list = append(list, gv{v3, v})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].good < list[j].good
	})
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = x.good
	}
	return out
}

// mergeObsessions puts the EU5 obsessions before the inherited ones, drops
// taboo goods and duplicates, and keeps at most MaxObsessions.
func mergeObsessions(eu5, inherited, taboos []string) []string {
	skip := map[string]bool{}
	for _, t := range taboos {
		skip[t] = true
	}
	var out []string
	for _, g := range append(append([]string{}, eu5...), inherited...) {
		if skip[g] || len(out) >= MaxObsessions {
			continue
		}
		skip[g] = true
		out = append(out, g)
	}
	return out
}

// religionTaboos returns the Victoria 3 taboos of a vanilla or new religion.
func (c *converter) religionTaboos(rel string) []string {
	for _, nr := range c.w.NewReligions {
		if nr.Key == rel {
			return nr.Taboos
		}
	}
	if n := c.g.Religions[rel]; n != nil {
		return n.ListOf("taboos")
	}
	return nil
}

// applyCultureGoods gives the cultures the converter creates the obsessions
// of their EU5 culture's goods demand (CultureGoods = new). Cultures mapped
// to a vanilla Victoria 3 culture keep that culture's obsessions.
func (c *converter) applyCultureGoods() {
	if c.opt.CultureGoods != "new" || c.opt.Defs == nil {
		return
	}
	rules := loadObsessionRules(c.opt.DataDir)
	n := 0
	for _, nc := range c.w.NewCultures {
		def := c.opt.Defs.Cultures[nc.EU5]
		if def == nil || len(def.Demand) == 0 {
			continue
		}
		eu := eu5Obsessions(def.Demand, rules)
		if len(eu) == 0 {
			continue
		}
		var inherited []string
		if base := c.g.CultureNodes[nc.Base]; base != nil {
			inherited = base.ListOf("obsessions")
		}
		merged := mergeObsessions(eu, inherited, c.religionTaboos(nc.Religion))
		have := map[string]bool{}
		for _, g := range inherited {
			have[g] = true
		}
		var added []string
		for _, g := range merged {
			if !have[g] {
				added = append(added, g)
			}
		}
		if len(added) == 0 {
			continue
		}
		nc.Obsessions = merged
		n++
		c.report("culture %-30s obsessions from EU5 goods demand: %s (now %s)", nc.Key, strings.Join(added, " "), strings.Join(merged, " "))
	}
	c.logf("Culture goods: %d new cultures got obsessions from EU5 goods demand (%.2f or more; data/culture_goods.txt).", n, rules.Threshold)
}
