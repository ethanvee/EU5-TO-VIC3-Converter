package output

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
)

// prefixes keep the copied EU5 flags and colours apart from Victoria 3's own
// (both games use names like "red" or "FRA" with different looks).
const (
	coaPrefix   = "eu5coa_"
	colorPrefix = "eu5_"
)

var (
	parentRe  = regexp.MustCompile(`(\bparent\s*=\s*)"?([A-Za-z0-9_.\-]+)"?`)
	colorRe   = regexp.MustCompile(`(\bcolor[1-5]\s*=\s*)"?([A-Za-z_][A-Za-z0-9_]*)"?`)
	textureRe = regexp.MustCompile(`[A-Za-z0-9_.\-]+\.(?:dds|tga|png)\b`)
	fileSafe  = regexp.MustCompile(`[^A-Za-z0-9_]+`)
)

// flagCopier turns EU5 coat of arms text into Victoria 3 text: parents and
// named colours get their prefixed names, and it remembers what it used.
type flagCopier struct {
	f       *eu5.Flags
	parents map[string]bool
	colors  map[string]bool
}

func (fc *flagCopier) rename(body string) string {
	body = parentRe.ReplaceAllStringFunc(body, func(m string) string {
		sm := parentRe.FindStringSubmatch(m)
		if fc.f.Coas[sm[2]] == nil {
			return m // not an EU5 flag: leave it to Victoria 3
		}
		fc.parents[sm[2]] = true
		return sm[1] + `"` + coaPrefix + sm[2] + `"`
	})
	return colorRe.ReplaceAllStringFunc(body, func(m string) string {
		sm := colorRe.FindStringSubmatch(m)
		if fc.f.Colors[sm[2]] == nil {
			return m // rgb { }, hsv { }, or color2 meaning "the flag's colour 2"
		}
		fc.colors[sm[2]] = true
		return sm[1] + `"` + colorPrefix + sm[2] + `"`
	})
}

// coatOfArms writes the flags of the converted countries. A country gets the
// flag EU5 shows for it (eu5.Flags.FlagFor), with the parts, colours and
// images it needs; Victoria 3 tags that are re-used keep their own flags, and a
// country without an EU5 flag gets a plain flag in its map colours.
func (wr *writer) coatOfArms() error {
	f := wr.w.Flags
	fc := &flagCopier{f: f, parents: map[string]bool{}, colors: map[string]bool{}}
	byItem := map[*eu5.CoaFile]map[int][]string{} // file -> entry item -> country tags using it
	var plain []string
	byTag, byDef := 0, 0
	for _, tag := range wr.w.Order {
		cc := wr.w.Countries[tag]
		if cc == nil || cc.Reused {
			continue
		}
		if f != nil && cc.EU5 != nil {
			if key, why := f.FlagFor(cc.EU5, wr.w.Save.Date); key != "" {
				e := f.Coas[key]
				if byItem[e.File] == nil {
					byItem[e.File] = map[int][]string{}
				}
				byItem[e.File][e.Item] = append(byItem[e.File][e.Item], tag)
				if why == "tag" {
					byTag++
				} else {
					byDef++
				}
				continue
			}
		}
		plain = append(plain, tag)
	}

	// the countries' own flags, then every parent they build on (and theirs)
	texts := map[*eu5.CoaFile]map[int]string{}
	add := func(cf *eu5.CoaFile, item int, s string) {
		if texts[cf] == nil {
			texts[cf] = map[int]string{}
		}
		texts[cf][item] += s
	}
	if f != nil {
		for _, cf := range f.Files {
			for item, tags := range byItem[cf] {
				body := fc.rename((&eu5.CoaEntry{File: cf, Item: item}).Body())
				for _, tag := range tags {
					add(cf, item, tag+" = "+body+"\n")
				}
			}
		}
		done := map[string]bool{}
		for {
			var todo []string
			for k := range fc.parents {
				if !done[k] {
					todo = append(todo, k)
				}
			}
			if len(todo) == 0 {
				break
			}
			sort.Strings(todo)
			for _, k := range todo {
				done[k] = true
				e := f.Coas[k]
				add(e.File, e.Item, coaPrefix+k+" = "+fc.rename(e.Body())+"\n")
			}
		}
	}

	var all strings.Builder
	n := 0
	if f != nil {
		for i, cf := range f.Files {
			if len(texts[cf]) == 0 {
				continue
			}
			var sb strings.Builder
			sb.WriteString(bom + "# EU5 flags from " + cf.Name + " (EU5 to Victoria 3 converter)\n")
			for j, it := range cf.Items {
				if it.Key == "" {
					sb.Write(cf.Text[it.Start:it.End]) // file-local @variables the flags use
					sb.WriteString("\n")
				} else if s, ok := texts[cf][j]; ok {
					sb.WriteString(s)
				}
			}
			all.WriteString(sb.String())
			name := fmt.Sprintf("common/coat_of_arms/coat_of_arms/zz_eu5tovic3_coa_%02d_%s.txt", i, fileSafe.ReplaceAllString(strings.TrimSuffix(cf.Name, ".txt"), "_"))
			if err := wr.write(name, sb.String()); err != nil {
				return err
			}
			n++
		}
	}

	if len(fc.colors) > 0 {
		var keys []string
		for k := range fc.colors {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var sb strings.Builder
		sb.WriteString(bom + "# EU5's flag colours (EU5 to Victoria 3 converter)\ncolors = {\n")
		for _, k := range keys {
			c := f.Colors[k].Clone()
			c.Key = colorPrefix + k
			sb.WriteString("\t" + pdx.Write([]*pdx.Node{c}, 0))
		}
		sb.WriteString("}\n")
		if err := wr.write("common/named_colors/zz_eu5tovic3_coa_colors.txt", sb.String()); err != nil {
			return err
		}
	}

	copied, missing := 0, 0
	if f != nil {
		seen := map[string]bool{}
		for _, t := range textureRe.FindAllString(all.String(), -1) {
			if seen[t] {
				continue
			}
			seen[t] = true
			found := false
			for _, d := range []string{"patterns", "colored_emblems", "textured_emblems"} {
				src := f.Textures[d][t]
				if src == "" {
					continue
				}
				found = true
				if _, err := os.Stat(filepath.Join(wr.w.Game.Dir, "gfx", "coat_of_arms", d, t)); err == nil {
					continue // Victoria 3 has this image
				}
				if err := wr.copyFile(src, "gfx/coat_of_arms/"+d+"/"+t); err != nil {
					return err
				}
				copied++
			}
			if !found {
				missing++
			}
		}
	}

	var sb strings.Builder
	sb.WriteString(bom)
	for _, tag := range plain {
		cc := wr.w.Countries[tag]
		c1, c2 := cc.Color, cc.Color2
		if c2 == [3]int{} || c2 == c1 {
			c2 = [3]int{255 - c1[0]/2, 255 - c1[1]/2, 255 - c1[2]/2}
		}
		fmt.Fprintf(&sb, "%s = {\n\tpattern = \"pattern_solid.tga\"\n\tcolor1 = rgb { %d %d %d }\n\tcolor2 = rgb { %d %d %d }\n", tag, c1[0], c1[1], c1[2], c1[0], c1[1], c1[2])
		fmt.Fprintf(&sb, "\tcolored_emblem = {\n\t\ttexture = \"ce_bicolor_bottom.dds\"\n\t\tcolor1 = rgb { %d %d %d }\n\t\tcolor2 = rgb { %d %d %d }\n\t}\n}\n", c2[0], c2[1], c2[2], c2[0], c2[1], c2[2])
	}
	if err := wr.write("common/coat_of_arms/coat_of_arms/zz_eu5tovic3_coa.txt", sb.String()); err != nil {
		return err
	}
	if f != nil {
		wr.logf("Flags: %d countries got their EU5 flag (%d by EU5's flag rules for their government, rank and date, %d by tag), %d a plain flag in their colours (no EU5 flag); %d shared EU5 flag parts, %d colours and %d images copied into %d flag files (%d images not found).",
			byTag+byDef, byDef, byTag, len(plain), len(fc.parents), len(fc.colors), copied, n, missing)
	}
	return nil
}

func (wr *writer) copyFile(src, rel string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	p := filepath.Join(wr.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	out, err := os.Create(p)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	wr.files++
	return out.Close()
}
