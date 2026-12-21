package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

const testClothes = `clothes = {
	usage = game
	fallback = default_clothes
	no_clothes = {
		dna_modifiers = { accessory = { mode = add gene = outfits template = no_outfit range = { 0 1 } } }
		weight = {
			base = 0
			modifier = {
				add = 5000
				should_be_fully_naked_portrait_trigger = yes
			}
		}
	}
	default_clothes = { weight = { base = 1 } }
	#old_clothes = {
	#	weight = { base = 7 }
	#}
	royal_clothes = {
		dna_modifiers = { accessory = { mode = add gene = coats template = royal range = { 0 1 } } }
		weight = {
			base = 0
			modifier = { # } a brace in a comment
				add = 10000
				scope:character ?= { is_ruler = yes }
			}
			# the end }
		}
	}
}
`

func TestUnclothedWeights(t *testing.T) {
	out, err := unclothedWeights(testClothes, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, bom) {
		t.Error("no BOM")
	}
	if !strings.Contains(out, "#	weight = { base = 7 }\n") {
		t.Error("a commented-out weight was changed")
	}
	list := pdx.Parse([]byte(out))[0]
	entries := 0
	for _, e := range list.Children {
		w := e.Get("weight")
		if w == nil {
			continue
		}
		entries++
		last := w.Children[len(w.Children)-1]
		if last.Key != "modifier" || last.Str(unclothedTrigger, "") != "yes" {
			t.Errorf("%s: the last modifier is not ours", e.Key)
			continue
		}
		if e.Key == "no_clothes" {
			if last.Str("add", "") != "5000" || last.Get("factor") != nil {
				t.Errorf("no_clothes gets %v", last)
			}
		} else if last.Str("factor", "") != "0" || last.Get("add") != nil {
			t.Errorf("%s keeps its weight", e.Key)
		}
	}
	if entries != 3 {
		t.Errorf("%d entries with a weight, want 3", entries)
	}
	// without our lines nothing else has changed
	var rest []string
	for _, l := range strings.Split(strings.TrimPrefix(out, bom), "\n") {
		if !strings.Contains(l, unclothedTrigger) {
			rest = append(rest, l)
		}
	}
	if a, b := strings.Fields(strings.Join(rest, " ")), strings.Fields(testClothes); strings.Join(a, " ") != strings.Join(b, " ") {
		t.Errorf("other text changed:\n%s", out)
	}
	for name, bad := range map[string]string{
		"no no_clothes": strings.Replace(testClothes, "no_clothes = {", "bare = {", 1),
		"brace missing": strings.TrimSuffix(testClothes, "}\n"),
		"brace extra":   testClothes + "}\n",
		"no weights":    "clothes = { }\n",
	} {
		if _, err := unclothedWeights(bad, true); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := unclothedWeights("accessories = { sash = { weight = { base = 5 } } }", false); err != nil {
		t.Errorf("accessories: %v", err)
	}
}

// Nobody under 18 may go unclothed: every way a character can get into the
// trigger has to pass both adult checks.
func TestUnclothedAdultsOnly(t *testing.T) {
	top := pdx.Parse([]byte(unclothedTriggerText([]string{"rel_a", "rel_b"})))
	if len(top) != 1 || top[0].Key != unclothedTrigger {
		t.Fatalf("not one trigger: %v", top)
	}
	if top[0].Str("should_show_nudity", "") != "yes" {
		t.Error("the game's own nudity setting is not checked")
	}
	pops, characters := 0, 0
	for _, and := range top[0].Get("OR").Children {
		if and.Key != "AND" {
			t.Fatalf("unexpected %q in the OR", and.Key)
		}
		switch {
		case and.Get("scope:character") != nil:
			characters++
			ch := and.Get("scope:character")
			if ch.Str("is_adult", "") != "yes" {
				t.Error("characters: is_adult is not checked")
			}
			age := ch.Get("age")
			if age == nil || age.Op != ">=" || age.Value != "18" {
				t.Errorf("characters: age is not checked: %v", age)
			}
			if len(ch.Get("OR").Children) != 2 {
				t.Error("characters: religions are missing")
			}
		case and.Get("scope:pop") != nil:
			pops++
			if and.Get("NOT").Str("exists", "") != "scope:character" {
				t.Error("pops: a character's portrait could pass as a pop's")
			}
		default:
			t.Errorf("neither a pop nor a character: %v", and)
		}
	}
	if pops != 1 || characters != 1 {
		t.Errorf("%d ways in for pops and %d for characters, want 1 and 1", pops, characters)
	}
}

func TestPortraitFiles(t *testing.T) {
	game, mod := t.TempDir(), t.TempDir()
	put := func(rel, text string) {
		p := filepath.Join(game, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var log []string
	wr := &writer{root: mod, w: &convert.World{Game: &v3.Game{Dir: game}, UnclothedReligions: []string{"eu5_ck3_adamites"}},
		logf: func(f string, a ...any) { log = append(log, f) }}
	made := func(rel string) bool {
		_, err := os.Stat(filepath.Join(mod, filepath.FromSlash(rel)))
		return err == nil
	}
	const trigger = "common/scripted_triggers/zz_eu5tovic3_portraits.txt"

	// a game without the files: a warning and nothing written
	if err := wr.portraits(); err != nil {
		t.Fatal(err)
	}
	if made(trigger) || len(log) != 1 || !strings.HasPrefix(log[0], "WARNING") {
		t.Errorf("without the game's files: trigger written %v, log %q", made(trigger), log)
	}
	put(portraitClothes, testClothes)
	put(portraitAccessories, "accessories = { sash = { weight = { base = 5 } } }\n")
	if err := wr.portraits(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{trigger, portraitClothes, portraitAccessories} {
		if !made(f) {
			t.Errorf("%s is not written", f)
		}
	}
}
