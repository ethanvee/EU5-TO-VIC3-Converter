package output

// Unclothed portraits for religions whose followers go unclothed in EU5 (the
// Adamites of a CK3 conversion). Only with TabooSource eu5 or ck3. Ported from
// Damiaan's EU5toVic3 converter (version 15).

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// portraits makes the followers of unclothed religions go unclothed in
// Victoria 3 portraits, as they do in EU5. Victoria 3 already has an
// unclothed outfit, chosen by the scripted trigger should_be_naked_trigger
// (for pops of a few cultures). The vanilla file that defines it is copied
// with that trigger extended to the religions' pops and characters. Like
// vanilla, it only shows when nudity is enabled in the game settings.
func (wr *writer) portraits() error {
	rels := wr.w.UnclothedReligions
	if len(rels) == 0 || wr.w.Game == nil {
		return nil
	}
	file, text, err := nakedTrigger(wr.w.Game.Dir, rels)
	if err != nil {
		wr.logf("WARNING: %v; unclothed portraits are not written.", err)
		return nil
	}
	if err := wr.write("common/scripted_triggers/"+file, text); err != nil {
		return err
	}
	wr.logf("Portraits: followers of %s go unclothed (when nudity is enabled in the Victoria 3 settings).", strings.Join(rels, ", "))
	return nil
}

// findNakedTrigger finds the vanilla scripted trigger file that defines
// should_be_naked_trigger in a Victoria 3 "game" folder.
func findNakedTrigger(gameDir string) (string, string) {
	dir := filepath.Join(gameDir, "common", "scripted_triggers")
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, f := range names {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			continue
		}
		if text := string(b); strings.Contains(text, "should_be_naked_trigger = {") || strings.Contains(text, "should_be_naked_trigger={") {
			return f, text
		}
	}
	return "", ""
}

// nakedTrigger returns the vanilla scripted trigger file that defines
// should_be_naked_trigger, with the trigger extended to the pops and
// characters of the given Victoria 3 religions.
func nakedTrigger(gameDir string, rels []string) (file, text string, err error) {
	file, text = findNakedTrigger(gameDir)
	if file == "" {
		return "", "", fmt.Errorf("should_be_naked_trigger not found in Victoria 3")
	}
	for _, b := range scriptTopBlocks(text) {
		if b.key != "should_be_naked_trigger" || b.end == 0 {
			continue
		}
		orig := text[b.start:b.end]
		open := strings.IndexByte(orig, '{')
		body := strings.TrimSpace(orig[open+1 : len(orig)-1])
		var sb strings.Builder
		sb.WriteString("should_be_naked_trigger = {\n\t# extended by the EU5 to Victoria 3 converter for unclothed religions\n\tOR = {\n\t\tAND = {\n\t\t\t")
		sb.WriteString(strings.ReplaceAll(body, "\n", "\n\t\t"))
		sb.WriteString("\n\t\t}\n")
		for _, r := range rels {
			fmt.Fprintf(&sb, "\t\tscope:pop ?= { religion = rel:%s }\n", r)
			fmt.Fprintf(&sb, "\t\tAND = {\n\t\t\tNOT = { exists = scope:pop }\n\t\t\tscope:character ?= { religion = rel:%s }\n\t\t}\n", r)
		}
		sb.WriteString("\t}\n}")
		out := text[:b.start] + sb.String() + text[b.end:]
		if !strings.HasPrefix(out, bom) {
			out = bom + out
		}
		return file, out, nil
	}
	return "", "", fmt.Errorf("should_be_naked_trigger could not be read")
}

// scriptTopBlock is one top-level "KEY = { ... }" block of a script file.
type scriptTopBlock struct {
	key        string
	start, end int // byte range including the closing brace
}

// scriptTopBlocks finds the top-level blocks of a script text without
// parsing it, so that the text can be copied unchanged.
func scriptTopBlocks(s string) []scriptTopBlock {
	var out []scriptTopBlock
	depth, i, n := 0, 0, len(s)
	keyStart, key := -1, ""
	isWord := func(c byte) bool { return unicode.IsLetter(rune(c)) || c == '_' || unicode.IsDigit(rune(c)) }
	for i < n {
		c := s[i]
		switch {
		case c == '#':
			for i < n && s[i] != '\n' {
				i++
			}
			continue
		case c == '"':
			i++
			for i < n && s[i] != '"' {
				i++
			}
		case c == '{':
			if depth == 0 && keyStart >= 0 {
				out = append(out, scriptTopBlock{key: key, start: keyStart})
			}
			depth++
		case c == '}':
			depth--
			if depth == 0 && len(out) > 0 && out[len(out)-1].end == 0 {
				out[len(out)-1].end = i + 1
				keyStart = -1
			}
		case depth == 0 && isWord(c):
			j := i
			for j < n && isWord(s[j]) {
				j++
			}
			keyStart, key = i, s[i:j]
			i = j
			continue
		}
		i++
	}
	return out
}
