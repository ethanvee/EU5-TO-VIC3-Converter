// Package mapping reads the converter's data tables.
package mapping

import (
	"bufio"
	"eu5tovic3/pdx"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// LoadKV reads "key = value" lines (configuration.txt and simple tables). # starts a comment.
func LoadKV(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := strings.TrimPrefix(sc.Text(), "\ufeff")
		inQ := false
		for i := 0; i < len(line); i++ {
			if line[i] == '"' {
				inQ = !inQ
			} else if line[i] == '#' && !inQ {
				line = line[:i]
				break
			}
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if strings.HasPrefix(v, "\"") && strings.HasSuffix(v, "\"") && len(v) >= 2 {
			v = v[1 : len(v)-1]
		}
		if k != "" {
			out[k] = v
		}
	}
	return out, sc.Err()
}

// Share is one EU5 location's share of a Victoria 3 province.
type Share struct {
	Location string
	Share    float64
}

// ProvinceMapping links every Victoria 3 land province to EU5 locations.
type ProvinceMapping struct {
	Links map[string][]Share // V3 province -> EU5 locations
	Area  map[string]float64 // V3 province -> size in map pixels
}

// LoadProvinceMapping reads data/province_mapping.txt.
func LoadProvinceMapping(path string) (*ProvinceMapping, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	pm := &ProvinceMapping{Links: map[string][]Share{}, Area: map[string]float64{}}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		fs := strings.Fields(line)
		if len(fs) < 2 {
			continue
		}
		a, _ := strconv.ParseFloat(fs[1], 64)
		pm.Area[fs[0]] = a
		for _, part := range fs[2:] {
			i := strings.LastIndexByte(part, ':')
			if i < 0 {
				continue
			}
			s, _ := strconv.ParseFloat(part[i+1:], 64)
			pm.Links[fs[0]] = append(pm.Links[fs[0]], Share{part[:i], s})
		}
	}
	return pm, sc.Err()
}

// Link is one "link = { key = value ... }" entry of an official-format table:
// every key with all its values, in order.
type Link struct {
	Keys  []string
	Vals  map[string][]string
	Block *pdx.Node
}

// Get returns the first value of key.
func (l *Link) Get(key string) string {
	if v := l.Vals[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

var macroDef = regexp.MustCompile(`(?m)^\s*@([A-Za-z0-9_]+)\s*=\s*"([^"]*)"`)

// LoadLinks reads a ParadoxGameConverters-style table (link = { ... } entries,
// with @name = "..." macros) and returns its links in file order.
func LoadLinks(path string) ([]*Link, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := strings.TrimPrefix(string(b), "\ufeff")
	macros := map[string]string{}
	for _, m := range macroDef.FindAllStringSubmatch(text, -1) {
		macros[m[1]] = m[2]
	}
	text = macroDef.ReplaceAllString(text, "")
	// expand @name inside links (longest names first)
	if len(macros) > 0 {
		text = regexp.MustCompile(`@([A-Za-z0-9_]+)`).ReplaceAllStringFunc(text, func(s string) string {
			if v, ok := macros[s[1:]]; ok {
				return v
			}
			return s
		})
	}
	var out []*Link
	var walk func(ns []*pdx.Node)
	walk = func(ns []*pdx.Node) {
		for _, n := range ns {
			if n.Key == "link" && n.IsBlock {
				l := &Link{Vals: map[string][]string{}, Block: n}
				for _, c := range n.Children {
					if c.Key == "" {
						continue
					}
					if _, seen := l.Vals[c.Key]; !seen {
						l.Keys = append(l.Keys, c.Key)
					}
					l.Vals[c.Key] = append(l.Vals[c.Key], c.Value)
				}
				out = append(out, l)
			} else if n.IsBlock {
				walk(n.Children) // version blocks such as 0.0.0 = { link = ... }
			}
		}
	}
	walk(pdx.Parse([]byte(text)))
	return out, nil
}
