package output

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
// images it needs. A re-used Victoria 3 tag gets it too, through its flag
// definitions (reusedFlagDefinitions); Victoria 3 nations the converter keeps
// as they are, and re-used tags without an EU5 flag, keep Victoria 3's flags.
// A new country without an EU5 flag gets a plain flag in its map colours.
func (wr *writer) coatOfArms() error {
	f := wr.w.Flags
	fc := &flagCopier{f: f, parents: map[string]bool{}, colors: map[string]bool{}}
	byItem := map[*eu5.CoaFile]map[int][]string{} // file -> entry item -> coat of arms names using it
	var plain, reused []string
	byTag, byDef := 0, 0
	for _, tag := range wr.w.Order {
		cc := wr.w.Countries[tag]
		if cc == nil || (cc.Reused && cc.EU5 == nil) {
			continue
		}
		if f != nil && cc.EU5 != nil {
			if key, why := f.FlagFor(cc.EU5, wr.w.Save.Date); key != "" {
				e := f.Coas[key]
				if byItem[e.File] == nil {
					byItem[e.File] = map[int][]string{}
				}
				name := tag
				if cc.Reused {
					name = reusedFlagPrefix + tag
					reused = append(reused, tag)
				}
				byItem[e.File][e.Item] = append(byItem[e.File][e.Item], name)
				if why == "tag" {
					byTag++
				} else {
					byDef++
				}
				continue
			}
		}
		if !cc.Reused {
			plain = append(plain, tag)
		}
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
		if ev := wr.w.Events; ev != nil && ev.CivilWar != nil {
			flag := ev.CivilWar.Country
			if slices.Contains(reused, flag) {
				flag = reusedFlagPrefix + flag
			}
			if err := wr.write("common/coat_of_arms/coat_of_arms/zz_eu5tovic3_civil_war.txt", warFlags(flag)); err != nil {
				return err
			}
			reused = append(reused, warTags...)
		}
		if err := wr.reusedFlagDefinitions(reused); err != nil {
			return err
		}
		var miss []string
		for _, tag := range plain {
			if ec := wr.w.Countries[tag].EU5; ec != nil {
				miss = append(miss, fmt.Sprintf("%s (EU5 %s, flag %q)", tag, ec.Tag, ec.Flag))
			}
		}
		if len(miss) > 0 {
			if len(miss) > 40 {
				miss = append(miss[:40], fmt.Sprintf("... and %d more", len(miss)-40))
			}
			wr.logf("Flags: no EU5 flag found for %s.", strings.Join(miss, ", "))
		}
		wr.logf("Flags: %d countries got their EU5 flag (%d by EU5's flag rules for their government, rank and date, %d by tag; %d of them re-use a Victoria 3 tag), %d a plain flag in their colours (no EU5 flag); %d shared EU5 flag parts, %d colours and %d images copied into %d flag files (%d images not found).",
			byTag+byDef, byDef, byTag, len(reused), len(plain), len(fc.parents), len(fc.colors), copied, n, missing)
	}
	return nil
}

// reusedFlagPrefix names the EU5 flag of a re-used Victoria 3 tag
// (Victoria 3 already has a coat of arms named after the tag).
const reusedFlagPrefix = "eu5flag_"

// keepVic3FlagPriority: a re-used tag keeps only Victoria 3's flag definitions
// above this priority (the flags of a communist, fascist or other revolution
// later in the game); the EU5 flag replaces the rest.
const keepVic3FlagPriority = 100

// reusedFlagDefinitions gives re-used Victoria 3 tags their EU5 flag. Victoria 3
// picks a tag's flag from its flag definition list (monarchy China flies
// CHI_han_empire, not CHI), so the converter rewrites the lists of these tags
// in copies of Victoria 3's flag definition files: the EU5 flag at priority
// keepVic3FlagPriority, plus Victoria 3's own definitions above it.
func (wr *writer) reusedFlagDefinitions(tags []string) error {
	if len(tags) == 0 {
		return nil
	}
	want := map[string]bool{}
	for _, t := range tags {
		want[t] = true
	}
	ours := func(tag string) *pdx.Node {
		fd := &pdx.Node{Key: "flag_definition", Op: "=", IsBlock: true}
		for _, kv := range [][2]string{{"coa", reusedFlagPrefix + tag}, {"subject_canton", reusedFlagPrefix + tag},
			{"allow_overlord_canton", "yes"}, {"priority", fmt.Sprint(keepVic3FlagPriority)}} {
			fd.Children = append(fd.Children, &pdx.Node{Key: kv[0], Op: "=", Value: kv[1]})
		}
		return fd
	}
	dir := filepath.Join(wr.w.Game.Dir, "common", "flag_definitions")
	ents, _ := os.ReadDir(dir)
	done := map[string]bool{}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var lists []*pdx.Node
		rest := pdx.RemoveTopLevel(b, func(key string, entry []byte) bool {
			if !want[key] || done[key] {
				return false
			}
			for _, n := range pdx.Parse(entry) {
				if n.Key == key && n.IsBlock {
					lists = append(lists, n)
				}
			}
			return true
		})
		if len(lists) == 0 {
			continue
		}
		var sb strings.Builder
		sb.Write(rest)
		sb.WriteString("\n# EU5 to Victoria 3 converter: these nations fly their EU5 flag\n")
		for _, l := range lists {
			done[l.Key] = true
			nl := &pdx.Node{Key: l.Key, Op: "=", IsBlock: true, Children: []*pdx.Node{ours(l.Key)}}
			for _, k := range l.Children {
				if k.Key == "includes" || (k.Key == "flag_definition" && k.Int("priority", 0) > keepVic3FlagPriority && !usesTemplate(k)) {
					nl.Children = append(nl.Children, k)
				}
			}
			sb.WriteString(pdx.Write([]*pdx.Node{nl}, 0))
		}
		if err := wr.write("common/flag_definitions/"+e.Name(), sb.String()); err != nil {
			return err
		}
	}
	// tags without a Victoria 3 list get one of their own
	var extra []*pdx.Node
	for _, t := range tags {
		if !done[t] {
			extra = append(extra, &pdx.Node{Key: t, Op: "=", IsBlock: true, Children: []*pdx.Node{ours(t)}})
		}
	}
	if len(extra) > 0 {
		return wr.write("common/flag_definitions/zz_eu5tovic3_flag_definitions.txt", bom+pdx.Write(extra, 0))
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

// usesTemplate: a flag definition with "coa = list ..." (a random template),
// which pdx.Write cannot write back.
func usesTemplate(n *pdx.Node) bool {
	for _, c := range n.Children {
		if !c.IsBlock && c.Value == "list" {
			return true
		}
	}
	return false
}
