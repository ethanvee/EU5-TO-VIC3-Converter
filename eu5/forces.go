package eu5

import (
	"math"
	"strconv"
	"strings"

	"eu5tovic3/pdx"
)

// Subunit is one EU5 regiment or ship (subunit_manager).
type Subunit struct {
	Owner     int64
	Home      int // location the regiment was raised in (0 = unknown)
	Type      string
	Levy      bool
	Strength  float64 // thousands of men; -1 = not in the save (ships, empty regiments)
	Mercenary bool
}

// Character is an EU5 character (character_db) who is still alive.
type Character struct {
	ID        int64
	FirstName string // localisation key, e.g. name_magnus, or name_paul.name_alvin
	Country   int64
	Culture   int
	Religion  int
	Dynasty   int64
	Birth     string
	Adm, Dip  float64
	Mil       float64
	Female    bool
	Traits    []string
	Role      string // general, admiral or explorer (an office held today), or ""
}

// Truce is a truce between two countries and the day it ends.
type Truce struct {
	A, B int64
	End  string
}

// readForces reads the EU5 armies and fleets (same fields as the
// ParadoxGameConverters EU5ToVic3 SubunitManager).
func (s *Save) readForces(b []byte, idx map[string]pdx.Span) {
	sp, ok := idx["subunit_manager"]
	if !ok {
		return
	}
	dsp, ok := pdx.FindChildSpan(b, sp, "database")
	if !ok {
		return
	}
	pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
		u := Subunit{Owner: atoi64(n.Str("owner", "0")), Home: n.Int("home", 0), Type: strings.Trim(n.Str("type", ""), "\"")}
		u.Levy = n.Get("levies") != nil
		u.Mercenary = n.Get("mercenary") != nil
		u.Strength = n.Float("strength", -1)
		if u.Type == "" || n.Get("owner") == nil {
			return
		}
		s.Subunits = append(s.Subunits, u)
	})
}

// readCharacters reads living characters and dynasty names (character_db,
// dynasty_manager), as the ParadoxGameConverters EU5ToVic3 CharacterManager does.
func (s *Save) readCharacters(b []byte, idx map[string]pdx.Span) {
	if sp, ok := idx["dynasty_manager"]; ok {
		if dsp, ok := pdx.FindChildSpan(b, sp, "database"); ok {
			pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
				name := strings.Trim(n.Str("name", ""), "\"")
				if name == "" {
					name = strings.Trim(n.Str("key", ""), "\"")
				}
				if name != "" {
					s.Dynasties[atoi64(k)] = name
				}
			})
		}
	}
	sp, ok := idx["character_db"]
	if !ok {
		return
	}
	dsp, ok := pdx.FindChildSpan(b, sp, "database")
	if !ok {
		return
	}
	pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
		if n.Get("death_data") != nil {
			return
		}
		ch := &Character{ID: atoi64(k), Country: atoi64(n.Str("country", "-1")), Culture: n.Int("culture", -1),
			Religion: n.Int("religion", -1), Dynasty: atoi64(n.Str("dynasty", "0")), Birth: strings.Trim(n.Str("birth_date", ""), "\""),
			Adm: n.Float("adm", 0), Dip: n.Float("dip", 0), Mil: n.Float("mil", 0), Female: n.Str("female", "no") == "yes"}
		if fn := n.Get("first_name"); fn != nil {
			if fn.IsBlock {
				ch.FirstName = strings.Trim(fn.Str("name", ""), "\"")
			} else {
				ch.FirstName = strings.Trim(fn.Value, "\"")
			}
		}
		for _, t := range n.Get("traits").Kids() {
			if t.Key == "" && t.Value != "" {
				ch.Traits = append(ch.Traits, strings.Trim(t.Value, "\""))
			} else if t.Key != "" {
				ch.Traits = append(ch.Traits, t.Key)
			}
		}
		// roles={ { type=ADMIRAL start=... end=... } { type=GENERAL start=... } }: only a role without an end is held today
		for _, r := range n.Get("roles").Kids() {
			if !r.IsBlock || r.Get("end") != nil {
				continue
			}
			switch strings.ToUpper(strings.Trim(r.Str("type", ""), "\"")) {
			case "GENERAL":
				ch.Role = "general"
			case "ADMIRAL":
				if ch.Role != "general" {
					ch.Role = "admiral"
				}
			case "EXPLORER":
				if ch.Role == "" {
					ch.Role = "explorer"
				}
			}
		}
		s.Characters[ch.ID] = ch
	})
}

// EU5's defines: a truce lasts TRUCE_YEARS and up to SCALED_TRUCE_YEARS more, at a
// war score of 100.
const (
	truceMonths  = 5 * 12
	scaledMonths = 10 * 12
)

// readCountryDiplomacy reads one country's entry of diplomacy_manager:
// rivals_2 = { list = { { country = X } } } and
// relations = { X = { last_war = 1834.10.1 war_score = 41 } }.
//
// A save has no truces, only what they follow from: last_war is the day the two made
// peace (checked in four saves against the days countries left the wars that are still
// listed) and war_score how clearly the war was won. While they are at war the entry
// names it (war = <id>), and there is no truce.
func (s *Save) readCountryDiplomacy(id int64, n *pdx.Node) {
	for _, r := range n.Get("rivals_2").Get("list").Kids() {
		if r.IsBlock && r.Get("country") != nil { // country 0 is a country too
			s.Rivals = append(s.Rivals, [2]int64{id, atoi64(r.Str("country", ""))})
		}
	}
	for _, rel := range n.Get("relations").Kids() {
		t, err := strconv.ParseInt(rel.Key, 10, 64)
		if err != nil || !rel.IsBlock {
			continue
		}
		peace := rel.Str("last_war", "")
		if peace == "" || rel.Get("war") != nil {
			continue
		}
		score := math.Min(math.Abs(rel.Float("war_score", 0)), 100)
		if end := addMonths(peace, truceMonths+int(math.Round(scaledMonths*score/100))); MonthsBetween(s.Date, end) > 0 {
			s.Truces = append(s.Truces, Truce{A: id, B: t, End: end})
		}
	}
}

// MonthsBetween counts the months from one date to another, rounded.
func MonthsBetween(from, to string) int {
	y, m, d := ParseDate(from)
	ey, em, ed := ParseDate(to)
	return int(math.Round(float64((ey-y)*365+(em-m)*30+(ed-d)) / 30.417))
}

// ParseDate splits y.m.d (missing parts are 1).
func ParseDate(d string) (y, m, day int) {
	p := strings.Split(strings.Trim(d, "\""), ".")
	y, m, day = 0, 1, 1
	if len(p) > 0 {
		y, _ = strconv.Atoi(p[0])
	}
	if len(p) > 1 {
		m, _ = strconv.Atoi(p[1])
	}
	if len(p) > 2 {
		day, _ = strconv.Atoi(p[2])
	}
	return
}

func addMonths(d string, months int) string {
	y, m, day := ParseDate(d)
	m += months
	y += (m - 1) / 12
	m = (m-1)%12 + 1
	return strconv.Itoa(y) + "." + strconv.Itoa(m) + "." + strconv.Itoa(day)
}

// readProvinceLevies reads the most levies each country can raise in each
// EU5 province (provinces database, army_levies = { <country> = { current max } }).
func (s *Save) readProvinceLevies(b []byte, idx map[string]pdx.Span) {
	s.ProvinceLevies = map[int64]map[int64]float64{}
	sp, ok := idx["provinces"]
	if !ok {
		return
	}
	dsp, ok := pdx.FindChildSpan(b, sp, "database")
	if !ok {
		return
	}
	pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
		al := n.Get("army_levies")
		if al == nil {
			return
		}
		for _, e := range al.Children {
			if !e.IsBlock || e.Key == "" {
				continue
			}
			if m := e.Float("max", 0); m > 0 {
				p := atoi64(k)
				if s.ProvinceLevies[p] == nil {
					s.ProvinceLevies[p] = map[int64]float64{}
				}
				s.ProvinceLevies[p][atoi64(e.Key)] += m
			}
		}
	})
}
