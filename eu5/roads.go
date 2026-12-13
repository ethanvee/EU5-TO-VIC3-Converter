package eu5

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"eu5tovic3/pdx"
)

// Road is an EU5 road between two locations. Level follows
// in_game/common/road_types: 1 gravel road, 2 paved road, 3 modern road, 4 railroad.
type Road struct {
	A, B  int
	Level int
}

// locKeys are field names (or none, for plain lists) that may hold the two ends of a road.
var locKeys = map[string]bool{"": true, "from": true, "to": true, "start": true, "end": true, "a": true, "b": true,
	"first": true, "second": true, "source": true, "target": true, "location": true, "location_a": true,
	"location_b": true, "start_location": true, "end_location": true, "from_location": true, "to_location": true}

var roadLevels = map[string]int{"gravel_road": 1, "paved_road": 2, "modern_road": 3, "railroad": 4}

// roadLevel reads a road type. pyeu5 (a Python library for EU5 saves) reads
// road_network = { { from=<loc> to=<loc> type=<road type> } ... } and strips a
// suffix from the type, so names like "paved_road_x" are matched by their stem.
func roadLevel(v string) int {
	v = strings.ToLower(strings.Trim(v, "\""))
	if l, ok := roadLevels[v]; ok {
		return l
	}
	switch {
	case strings.Contains(v, "railroad") || strings.Contains(v, "railway"):
		return 4
	case strings.Contains(v, "modern_road"):
		return 3
	case strings.Contains(v, "paved_road"):
		return 2
	case strings.Contains(v, "gravel_road") || strings.Contains(v, "dirt_road"):
		return 1
	}
	return 0
}

// readRoads finds the road network in the save. Its layout isn't documented,
// so every top-level block whose name mentions roads is searched for the shapes
// a road can take: { <loc> <loc> <type> }, { from=<loc> to=<loc> type=<type> }
// and <loc> = { <loc> = <type> }. Location ids must exist. What was found, or
// a sample when nothing was, goes to s.RoadInfo for the log.
func (s *Save) readRoads(b []byte, idx map[string]pdx.Span) {
	var keys []string
	for k := range idx {
		if strings.Contains(strings.ToLower(k), "road") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		s.RoadInfo = "no top-level block about roads in the save"
		return
	}
	seen := map[[2]int]int{}
	isLoc := func(v string) (int, bool) {
		n, err := strconv.Atoi(strings.Trim(v, "\""))
		if err != nil {
			return 0, false
		}
		_, ok := s.Locations[n]
		return n, ok
	}
	add := func(a, b, lv int) {
		if a == b || lv <= 0 {
			return
		}
		if a > b {
			a, b = b, a
		}
		if lv > seen[[2]int{a, b}] {
			seen[[2]int{a, b}] = lv
		}
	}
	var walk func(n *pdx.Node)
	walk = func(n *pdx.Node) {
		var locs []int
		lv := 0
		leaf := true
		for _, ch := range n.Children {
			if ch.IsBlock {
				leaf = false
				// <loc> = { <loc> = <type> }
				if a, ok := isLoc(ch.Key); ok {
					for _, g := range ch.Children {
						if bb, ok := isLoc(g.Key); ok && !g.IsBlock {
							add(a, bb, roadLevel(g.Value))
						}
					}
				}
				walk(ch)
				continue
			}
			key := strings.ToLower(ch.Key)
			switch {
			case roadLevel(ch.Value) > 0:
				lv = roadLevel(ch.Value)
			case key == "type" || key == "road_type" || key == "level":
				if v, err := strconv.Atoi(ch.Value); err == nil && v >= 0 && v <= 4 {
					if key == "level" {
						lv = v
					} else {
						lv = v + 1 // index into road_types
					}
				}
			case locKeys[key]:
				if l, ok := isLoc(ch.Value); ok {
					locs = append(locs, l)
				}
			}
		}
		if leaf && len(locs) >= 2 && lv > 0 {
			add(locs[0], locs[1], lv)
		}
	}
	for _, k := range keys {
		walk(pdx.ParseSpan(b, idx[k]))
	}
	for k, lv := range seen {
		s.Roads = append(s.Roads, Road{A: k[0], B: k[1], Level: lv})
	}
	sort.Slice(s.Roads, func(i, j int) bool {
		if s.Roads[i].A != s.Roads[j].A {
			return s.Roads[i].A < s.Roads[j].A
		}
		return s.Roads[i].B < s.Roads[j].B
	})
	count := [5]int{}
	for _, r := range s.Roads {
		count[r.Level]++
	}
	if len(s.Roads) > 0 {
		s.RoadInfo = fmt.Sprintf("%d road segments in %s: %d gravel, %d paved, %d modern roads, %d railroads",
			len(s.Roads), strings.Join(keys, ", "), count[1], count[2], count[3], count[4])
		return
	}
	sample := string(b[idx[keys[0]].Start:min(idx[keys[0]].End, idx[keys[0]].Start+400)])
	sample = strings.Join(strings.Fields(sample), " ")
	s.RoadInfo = fmt.Sprintf("no road segments recognised in %s; the block starts: %s", strings.Join(keys, ", "), sample)
}
