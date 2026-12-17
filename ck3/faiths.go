// Package ck3 reads the faiths and rites of a Crusader Kings III save.
package ck3

import (
	"eu5tovic3/pdx"
	"fmt"
	"strconv"
)

// Rite is a CK3 rite (CK3 1.20 and later) or faith (older saves), with the
// tenets and doctrines that are in force for it.
type Rite struct {
	Tag       string
	FaithTag  string   // the faith a rite belongs to ("" for a faith)
	Tenets    []string // tenets with status core (a rite's own; its faith's when it lists none)
	Doctrines []string
}

// Data is what the converter reads from a CK3 save.
type Data struct {
	Date  string
	Rites map[string]*Rite // by tag (rites and faiths)
}

// Load reads faiths and rites from the text of a CK3 save (already
// unpacked or melted).
func Load(b []byte) (*Data, error) {
	idx := pdx.IndexTopLevel(b)
	d := &Data{Rites: map[string]*Rite{}}
	if sp, ok := idx["meta_data"]; ok {
		d.Date = pdx.ParseSpan(b, sp).Str("meta_date", "")
	}
	faiths := map[int]*Rite{}
	read := func(n *pdx.Node) *Rite {
		r := &Rite{Tag: n.Str("tag", "")}
		if t := n.Get("tenets"); t != nil {
			for _, x := range t.Children {
				if x.IsBlock && x.Str("status", "") == "core" {
					if k := x.Str("tenet", ""); k != "" {
						r.Tenets = append(r.Tenets, k)
					}
				}
			}
		}
		for _, x := range n.Children {
			if x.Key == "doctrine" && !x.IsBlock {
				r.Doctrines = append(r.Doctrines, x.Value)
			}
		}
		return r
	}
	// faiths: top level (CK3 1.20+) or inside religion={} (older saves)
	fsp, ok := idx["faiths"]
	if !ok {
		if rsp, ok2 := idx["religion"]; ok2 {
			fsp, ok = pdx.FindChildSpan(b, rsp, "faiths")
		}
	}
	if !ok {
		return nil, fmt.Errorf("the CK3 save has no faiths - is it a CK3 save?")
	}
	if dsp, ok := pdx.FindChildSpan(b, fsp, "database"); ok {
		fsp = dsp
	}
	pdx.ForEachEntry(b, fsp, func(k string, n *pdx.Node) {
		if !n.IsBlock {
			return
		}
		r := read(n)
		if r.Tag == "" {
			return
		}
		id, _ := strconv.Atoi(k)
		faiths[id] = r
		d.Rites[r.Tag] = r
	})
	if sp, ok := idx["rites"]; ok {
		if dsp, ok := pdx.FindChildSpan(b, sp, "database"); ok {
			sp = dsp
		}
		pdx.ForEachEntry(b, sp, func(k string, n *pdx.Node) {
			if !n.IsBlock {
				return
			}
			data := n.Get("data")
			if data == nil {
				data = n
			}
			r := read(data)
			if r.Tag == "" {
				return
			}
			if f := faiths[n.Int("faith", -1)]; f != nil {
				r.FaithTag = f.Tag
				// a rite lists the status of every tenet itself (a rite of
				// the Adamites can drop Natural Primitivism), so the faith's
				// tenets and doctrines only count when the rite has none
				if data.Get("tenets") == nil {
					r.Tenets = f.Tenets
				}
				if len(r.Doctrines) == 0 {
					r.Doctrines = f.Doctrines
				}
			}
			d.Rites[r.Tag] = r // a rite tag can repeat its faith's tag (adamites): the rite wins
		})
	}
	return d, nil
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range [][]string{a, b} {
		for _, x := range l {
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
	}
	return out
}
