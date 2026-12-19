package eu5

import (
	"path/filepath"
	"sort"
	"strings"

	"eu5tovic3/pdx"
)

// BuildingDef is an EU5 building definition (in_game/common/building_types), as
// far as the economy needs it: what a production building makes and how
// advanced it is.
type BuildingDef struct {
	Category   string   // consumer_goods_category, basic_industry_category, ...
	Obsolete   string   // the building it replaces: the previous step of its chain
	Employment string   // employment_size: guild_employment ... mills_employment
	IsMill     bool     // is_mill = yes
	Produces   []string // goods made by its own production methods
}

// loadBuildingDefs reads the building types of the given roots in order (later
// ones win). A mod's INJECT: adds to a type; any other key replaces it.
func loadBuildingDefs(roots []string) map[string]*BuildingDef {
	out := map[string]*BuildingDef{}
	for _, r := range roots {
		walkScript(filepath.Join(r, "in_game", "common", "building_types"), func(ns []*pdx.Node) {
			for _, n := range ns {
				if !n.IsBlock || n.Key == "" {
					continue
				}
				key, inject := n.Key, false
				if i := strings.Index(key, ":"); i >= 0 {
					inject = strings.HasSuffix(key[:i], "INJECT")
					key = key[i+1:]
				}
				b := out[key]
				if b == nil || !inject {
					b = &BuildingDef{}
					out[key] = b
				}
				if v := n.Str("category", ""); v != "" {
					b.Category = v
				}
				if v := n.Str("obsolete", ""); v != "" {
					b.Obsolete = v
				}
				if v := n.Str("employment_size", ""); v != "" {
					b.Employment = v
				}
				if n.Str("is_mill", "") == "yes" {
					b.IsMill = true
				}
				seen := map[string]bool{}
				for _, g := range b.Produces {
					seen[g] = true
				}
				for _, pm := range n.Get("unique_production_methods").Kids() {
					if g := pm.Str("produced", ""); pm.IsBlock && g != "" && !seen[g] {
						seen[g] = true
						b.Produces = append(b.Produces, g)
					}
				}
				sort.Strings(b.Produces)
			}
		})
	}
	return out
}
