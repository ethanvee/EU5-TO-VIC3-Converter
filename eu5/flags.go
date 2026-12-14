package eu5

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"eu5tovic3/pdx"
)

// Flags holds EU5's coats of arms (flags), the flag definitions that choose
// between them, the named colours they use and where their images are.
type Flags struct {
	Coas   map[string]*CoaEntry
	Files  []*CoaFile
	lists  map[string]*pdx.Node // flag definition lists by name (a tag, or DEFAULT)
	Colors map[string]*pdx.Node // named colours (name -> colour node, e.g. hsv360 { ... })
	// Textures maps an image folder (patterns, colored_emblems, textured_emblems)
	// to its files: file name -> full path (mods win over the game).
	Textures map[string]map[string]string
}

// CoaFile is one EU5 coat_of_arms file. Its @variables are file-local, so a
// flag is written out together with the variables of its own file.
type CoaFile struct {
	Name  string
	Text  []byte
	Items []CoaItem // variable lines and entries, in file order
}

// CoaItem is a variable line ("@x = 1") or a coat of arms entry in a file.
type CoaItem struct {
	Key        string // "" for a variable line
	Start, End int
}

// CoaEntry is one coat of arms ("KEY = { pattern = ... }").
type CoaEntry struct {
	Key  string
	File *CoaFile
	Item int // index in File.Items
}

// Body is the entry's value text ("{ ... }").
func (e *CoaEntry) Body() string {
	it := e.File.Items[e.Item]
	s := string(e.File.Text[it.Start:it.End])
	if i := strings.Index(s, "="); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}
	return s
}

var varLine = regexp.MustCompile(`(?m)^[ \t]*@[A-Za-z_][A-Za-z0-9_]*[ \t]*=[^\n]*`)

// flagRoots lists the folders EU5 reads flags from: the game, then the mods (the
// later wins, as in LoadDefs), each in main_menu and in_game.
func flagRoots(gameDir string, modDirs []string) []string {
	var out []string
	for _, r := range append([]string{gameDir}, reverse(modDirs)...) {
		out = append(out, filepath.Join(r, "main_menu"), filepath.Join(r, "in_game"))
	}
	return out
}

// txtFiles returns the .txt files of dir in every root, a later root's file
// replacing an earlier one of the same name (how the game loads mods).
func txtFiles(roots []string, rel string) []string {
	byName := map[string]string{}
	for _, r := range roots {
		ents, err := os.ReadDir(filepath.Join(r, rel))
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
				byName[e.Name()] = filepath.Join(r, rel, e.Name())
			}
		}
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = byName[n]
	}
	return out
}

// LoadFlags reads EU5's flags from gameDir (<EU5>/game) and the mod folders.
func LoadFlags(gameDir string, modDirs []string) *Flags {
	f := &Flags{Coas: map[string]*CoaEntry{}, lists: map[string]*pdx.Node{}, Colors: map[string]*pdx.Node{},
		Textures: map[string]map[string]string{}}
	roots := flagRoots(gameDir, modDirs)
	for _, p := range txtFiles(roots, filepath.Join("common", "coat_of_arms", "coat_of_arms")) {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		f.addCoaFile(filepath.Base(p), b)
	}
	for _, p := range txtFiles(roots, filepath.Join("common", "flag_definitions")) {
		if b, err := os.ReadFile(p); err == nil {
			for _, n := range pdx.Parse(b) {
				if n.IsBlock && n.Key != "" && !strings.HasPrefix(n.Key, "@") {
					f.lists[n.Key] = n
				}
			}
		}
	}
	for _, p := range txtFiles(roots, filepath.Join("common", "named_colors")) {
		if b, err := os.ReadFile(p); err == nil {
			for _, n := range pdx.Parse(b) {
				if n.Key == "colors" {
					for _, c := range n.Kids() {
						if c.Key != "" && c.IsBlock {
							f.Colors[c.Key] = c
						}
					}
				}
			}
		}
	}
	for _, r := range roots {
		for _, d := range []string{"patterns", "colored_emblems", "textured_emblems"} {
			ents, err := os.ReadDir(filepath.Join(r, "gfx", "coat_of_arms", d))
			if err != nil {
				continue
			}
			if f.Textures[d] == nil {
				f.Textures[d] = map[string]string{}
			}
			for _, e := range ents {
				if !e.IsDir() {
					f.Textures[d][e.Name()] = filepath.Join(r, "gfx", "coat_of_arms", d, e.Name())
				}
			}
		}
	}
	return f
}

func (f *Flags) addCoaFile(name string, b []byte) {
	cf := &CoaFile{Name: name, Text: b}
	var items []CoaItem
	for _, e := range pdx.TopLevelEntries(b) {
		if e.Key == "" || strings.HasPrefix(e.Key, "@") || !strings.Contains(string(b[e.Start:e.End]), "{") {
			continue
		}
		items = append(items, CoaItem{Key: e.Key, Start: e.Start, End: e.End})
	}
	entries := len(items)
	for _, m := range varLine.FindAllIndex(b, -1) {
		inside := false
		for _, it := range items[:entries] {
			if m[0] >= it.Start && m[0] < it.End {
				inside = true
				break
			}
		}
		if !inside {
			items = append(items, CoaItem{Start: m[0], End: m[1]})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Start < items[j].Start })
	cf.Items = items
	for i, it := range items {
		if it.Key != "" {
			f.Coas[it.Key] = &CoaEntry{Key: it.Key, File: cf, Item: i}
		}
	}
	f.Files = append(f.Files, cf)
}

// FlagFor picks the EU5 coat of arms a country shows: the flag definition of
// its tag with the highest priority whose trigger holds (only triggers the
// converter can check from the save: government type, reforms, rank and date;
// a definition with any other condition is skipped), else the coat of arms
// named after the tag. It returns "" when EU5 has no flag for the country.
func (f *Flags) FlagFor(c *Country, saveDate string) (key, why string) {
	year := 0
	if i := strings.Index(saveDate, "."); i > 0 {
		year, _ = strconv.Atoi(saveDate[:i])
	}
	for _, tag := range []string{c.Flag, c.Tag} {
		if tag == "" {
			continue
		}
		best, bestPrio := "", 0
		for _, d := range f.definitions(tag, map[string]bool{}) {
			coa := d.Get("coa")
			if coa == nil || coa.Value == "" || coa.Value == "list" || f.Coas[coa.Value] == nil {
				continue
			}
			prio := d.Int("priority", 0)
			if best != "" && prio <= bestPrio {
				continue
			}
			if t := d.Get("trigger"); t != nil && evalAll(t.Kids(), c, year) != triTrue {
				continue
			}
			best, bestPrio = coa.Value, prio
		}
		if best != "" {
			return best, "flag definition"
		}
		if f.Coas[tag] != nil {
			return tag, "tag"
		}
	}
	return "", ""
}

// definitions lists the flag_definition blocks of list name and the lists it includes.
func (f *Flags) definitions(name string, seen map[string]bool) []*pdx.Node {
	l := f.lists[name]
	if l == nil || seen[name] {
		return nil
	}
	seen[name] = true
	var out []*pdx.Node
	for _, k := range l.Kids() {
		switch k.Key {
		case "flag_definition":
			if k.IsBlock {
				out = append(out, k)
			}
		case "includes":
			out = append(out, f.definitions(k.Value, seen)...)
		}
	}
	return out
}

type tri int

const (
	triUnknown tri = iota
	triTrue
	triFalse
)

func triOf(b bool) tri {
	if b {
		return triTrue
	}
	return triFalse
}

func (t tri) not() tri {
	switch t {
	case triTrue:
		return triFalse
	case triFalse:
		return triTrue
	}
	return triUnknown
}

func evalAll(ns []*pdx.Node, c *Country, year int) tri {
	res := triTrue
	for _, n := range ns {
		switch evalTrigger(n, c, year) {
		case triFalse:
			return triFalse
		case triUnknown:
			res = triUnknown
		}
	}
	return res
}

func evalAny(ns []*pdx.Node, c *Country, year int) tri {
	res := triFalse
	for _, n := range ns {
		switch evalTrigger(n, c, year) {
		case triTrue:
			return triTrue
		case triUnknown:
			res = triUnknown
		}
	}
	return res
}

// ageYears are the years the EU5 ages start (from 00_flag_definitions.txt).
var ageYears = map[string]int{
	"coa_def_renaissance_age_2_trigger": 1342,
	"coa_def_discovery_age_3_trigger":   1437,
	"coa_def_reformation_age_4_trigger": 1537,
	"coa_def_absolutism_age_5_trigger":  1637,
	"coa_def_revolutions_age_6_trigger": 1737,
	"coa_def_date_after_1600":           1600,
	"coa_def_date_after_1600_trigger":   1600,
}

func hasString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func rankAtLeast(rank, min string) tri {
	order := map[string]int{"rank_county": 1, "rank_duchy": 2, "rank_kingdom": 3, "rank_empire": 4}
	r := order[rank]
	if r == 0 {
		return triUnknown
	}
	return triOf(r >= order[min])
}

func evalTrigger(n *pdx.Node, c *Country, year int) tri {
	switch n.Key {
	case "AND":
		return evalAll(n.Kids(), c, year)
	case "OR":
		return evalAny(n.Kids(), c, year)
	case "NOT", "NOR":
		return evalAny(n.Kids(), c, year).not()
	case "NAND":
		return evalAll(n.Kids(), c, year).not()
	}
	if n.IsBlock || (n.Value != "yes" && n.Value != "no") {
		return triUnknown
	}
	var t tri
	gov := strings.TrimPrefix(c.Government, "government_type:")
	switch n.Key {
	case "coa_def_monarchy_trigger", "coa_monarchy_trigger":
		t = triOf(gov == "monarchy")
	case "coa_def_republic_trigger", "coa_republic_trigger":
		t = triOf(gov == "republic")
	case "coa_def_theocracy_trigger", "coa_theocracy_trigger":
		t = triOf(gov == "theocracy")
	case "coa_def_revolutionary_republic_trigger", "coa_revolutionary_republic_trigger":
		t = triOf(hasString(c.Reforms, "revolutionary_republic"))
	case "coa_def_absolute_monarchy_trigger":
		t = triOf(gov == "monarchy" && (hasString(c.Reforms, "french_centralized_monarchy") || hasString(c.Reforms, "centralization_of_power_act")))
	case "coa_def_empire_trigger":
		t = rankAtLeast(c.Rank, "rank_empire")
	case "coa_def_kingdom_or_higher_trigger":
		t = rankAtLeast(c.Rank, "rank_kingdom")
	case "coa_def_duchy_or_higher_trigger":
		t = rankAtLeast(c.Rank, "rank_duchy")
	default:
		y, ok := ageYears[n.Key]
		if !ok || year == 0 {
			return triUnknown
		}
		t = triOf(year >= y)
	}
	if n.Value == "no" {
		return t.not()
	}
	return t
}

// ListNames returns the names of the flag definition lists (for tests).
func (f *Flags) ListNames() []string {
	var out []string
	for k := range f.lists {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
