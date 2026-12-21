package output

// Unclothed portraits for religions whose followers go unclothed in EU5 (the
// Adamites of a CK3 conversion), for UnclothedPortraits = on and for
// TabooSource = eu5 or ck3.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	portraitClothes     = "gfx/portraits/portrait_modifiers/01_clothes.txt"
	portraitAccessories = "gfx/portraits/portrait_modifiers/01_accessories.txt"
	unclothedTrigger    = "eu5tovic3_unclothed_trigger"
)

// portraits makes the adult followers of unclothed religions go unclothed in
// Victoria 3 portraits, as they do in EU5. Victoria 3 has an unclothed outfit
// of its own (no_clothes, private parts covered) that vanilla gives the pops
// of three cultures. The game draws one outfit by weight, and the 5 000 of
// no_clothes loses most draws against a royal dress of 10 000 or more. So the
// vanilla lists of clothes and of accessories (sashes, medals) are copied from
// the installed game with no_clothes as the only outfit left for these people.
// Headgear is a list of its own and stays. Like vanilla, it only shows when
// nudity is enabled in the game settings.
func (wr *writer) portraits() error {
	rels := wr.w.UnclothedReligions
	if len(rels) == 0 || wr.w.Game == nil {
		return nil
	}
	files := map[string]string{
		"common/scripted_triggers/zz_eu5tovic3_portraits.txt": bom + unclothedTriggerText(rels),
	}
	for _, f := range []string{portraitClothes, portraitAccessories} {
		b, err := os.ReadFile(filepath.Join(wr.w.Game.Dir, filepath.FromSlash(f)))
		if err == nil {
			files[f], err = unclothedWeights(string(b), f == portraitClothes)
		}
		if err != nil {
			wr.logf("WARNING: %s: %v; unclothed portraits are not written.", f, err)
			return nil
		}
	}
	for _, f := range keys(files) {
		if err := wr.write(f, files[f]); err != nil {
			return err
		}
	}
	wr.logf("Portraits: adult followers of %s go unclothed (when nudity is enabled in the Victoria 3 settings).", strings.Join(rels, ", "))
	return nil
}

// unclothedTriggerText is the scripted trigger for who goes unclothed: pops
// (always shown as adults) and characters of the religions. Characters under
// 18 never do; is_adult alone would not be enough, as it starts at 16
// (Victoria 3's ADULT_AGE).
func unclothedTriggerText(rels []string) string {
	var or strings.Builder
	for _, r := range rels {
		fmt.Fprintf(&or, "\t\t\t\t\treligion = rel:%s\n", r)
	}
	return `# Written by the EU5 to Victoria 3 converter: who goes unclothed in portraits.
` + unclothedTrigger + ` = {
	should_show_nudity = yes
	OR = {
		AND = {
			exists = scope:pop
			NOT = { exists = scope:character }
			scope:pop = {
				OR = {
` + or.String() + `				}
			}
		}
		AND = {
			exists = scope:character
			scope:character = {
				# adults only
				is_adult = yes
				age >= 18
				OR = {
` + or.String() + `				}
			}
		}
	}
}
`
}

// unclothedWeights returns the text of a vanilla portrait modifier list
// ("group = { entry = { ... weight = { ... } } ... }") in which every entry
// weighs nothing for unclothed people, except the entry no_clothes. The rest
// of the text stays as it is. clothes: the list must have that entry.
func unclothedWeights(text string, clothes bool) (string, error) {
	const (
		never  = "\n\t\t\tmodifier = { factor = 0 " + unclothedTrigger + " = yes }\n\t\t"
		always = "\n\t\t\tmodifier = { add = 5000 " + unclothedTrigger + " = yes }\n\t\t"
	)
	isWord := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	var sb strings.Builder
	depth, copied := 0, 0          // copied: text up to here is in sb
	entry, word := "", ""          // the open entry; the last word read
	inWeight, bare := false, false // inside a weight block; no_clothes was found
	weights := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '#':
			for i < len(text) && text[i] != '\n' {
				i++
			}
		case c == '"':
			for i++; i < len(text) && text[i] != '"'; i++ {
			}
		case c == '{':
			switch {
			case depth == 1:
				entry = word
			case depth == 2 && word == "weight":
				inWeight = true
			}
			depth++
			word = ""
		case c == '}':
			if inWeight && depth == 3 {
				sb.WriteString(strings.TrimRight(text[copied:i], " \t\r\n"))
				if entry == "no_clothes" {
					sb.WriteString(always)
					bare = true
				} else {
					sb.WriteString(never)
				}
				copied = i
				inWeight = false
				weights++
			}
			if depth--; depth < 0 {
				return "", errors.New("unexpected layout (a closing brace too many)")
			}
		case isWord(c):
			j := i
			for j < len(text) && isWord(text[j]) {
				j++
			}
			word = text[i:j]
			i = j - 1
		}
	}
	sb.WriteString(text[copied:])
	switch {
	case depth != 0:
		return "", errors.New("unexpected layout (a closing brace missing)")
	case weights == 0:
		return "", errors.New("unexpected layout (no weights found)")
	case clothes && !bare:
		return "", errors.New("no entry no_clothes found")
	}
	out := sb.String()
	if !strings.HasPrefix(out, bom) {
		out = bom + out
	}
	return out, nil
}
