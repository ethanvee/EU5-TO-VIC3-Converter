package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

func put(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCoatOfArmsFromEU5(t *testing.T) {
	eu5Game, v3Game, out := t.TempDir(), t.TempDir(), t.TempDir()
	mm := filepath.Join(eu5Game, "main_menu")
	put(t, filepath.Join(mm, "common/coat_of_arms/coat_of_arms/a.txt"), `@semy = 0.27
sub_cross = { pattern = "pattern_solid.dds" colored_emblem = { texture = "ce_cross.dds" color1 = "white" } }
VEN = {
	pattern = "pattern_solid.dds"
	color1 = "red"
	color2 = color1
	colored_emblem = { texture = "ce_lion.dds" color1 = "yellow" instance = { scale = { @semy @semy } } }
	sub = { parent = "sub_cross" }
}
`)
	put(t, filepath.Join(mm, "common/named_colors/c.txt"), "colors = {\n red = hsv360 { 358 85 52 }\n white = hsv360 { 0 0 92 }\n yellow = rgb { 255 200 0 }\n}\n")
	put(t, filepath.Join(mm, "gfx/coat_of_arms/patterns/pattern_solid.dds"), "eu5 pattern")
	put(t, filepath.Join(mm, "gfx/coat_of_arms/colored_emblems/ce_lion.dds"), "eu5 lion")
	put(t, filepath.Join(mm, "gfx/coat_of_arms/colored_emblems/ce_cross.dds"), "eu5 cross")
	put(t, filepath.Join(v3Game, "gfx/coat_of_arms/colored_emblems/ce_cross.dds"), "vic3 cross")

	w := &convert.World{Countries: map[string]*convert.Country{}, Game: &v3.Game{Dir: v3Game}, Save: &eu5.Save{Date: "1813.1.1"},
		Flags: eu5.LoadFlags(eu5Game, nil), Order: []string{"Z01", "Z02", "VEN"}}
	w.Countries["Z01"] = &convert.Country{Tag: "Z01", EU5: &eu5.Country{Tag: "VEN", Flag: "VEN"}}
	w.Countries["Z02"] = &convert.Country{Tag: "Z02", Color: [3]int{10, 20, 30}, EU5: &eu5.Country{Tag: "QQQ"}}
	w.Countries["VEN"] = &convert.Country{Tag: "VEN", Reused: true, EU5: &eu5.Country{Tag: "VEN", Flag: "VEN"}}
	wr := &writer{root: out, w: w, logf: t.Logf}
	if err := wr.coatOfArms(); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	flags := read("common/coat_of_arms/coat_of_arms/zz_eu5tovic3_coa_00_a.txt")
	for _, want := range []string{"@semy = 0.27", "Z01 = {", `color1 = "eu5_red"`, "color2 = color1", `parent = "eu5coa_sub_cross"`, "eu5coa_sub_cross = {", `color1 = "eu5_white"`} {
		if !strings.Contains(flags, want) {
			t.Errorf("flag file lacks %q:\n%s", want, flags)
		}
	}
	if strings.Contains(flags, "VEN = {") {
		t.Error("a re-used Victoria 3 tag should keep its own flag")
	}
	if plain := read("common/coat_of_arms/coat_of_arms/zz_eu5tovic3_coa.txt"); !strings.Contains(plain, "Z02 = {") || strings.Contains(plain, "Z01") {
		t.Errorf("plain flags: %s", plain)
	}
	if c := read("common/named_colors/zz_eu5tovic3_coa_colors.txt"); !strings.Contains(c, "eu5_red = hsv360 { 358 85 52 }") || !strings.Contains(c, "eu5_yellow = rgb { 255 200 0 }") {
		t.Errorf("colours: %s", c)
	}
	if read("gfx/coat_of_arms/colored_emblems/ce_lion.dds") != "eu5 lion" || read("gfx/coat_of_arms/patterns/pattern_solid.dds") != "eu5 pattern" {
		t.Error("EU5 images not copied")
	}
	if _, err := os.Stat(filepath.Join(out, "gfx/coat_of_arms/colored_emblems/ce_cross.dds")); err == nil {
		t.Error("an image Victoria 3 has should not be copied")
	}
}
