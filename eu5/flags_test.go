package eu5

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFlagFor(t *testing.T) {
	game := t.TempDir()
	mm := filepath.Join(game, "main_menu")
	writeFile(t, filepath.Join(mm, "common/coat_of_arms/coat_of_arms/a.txt"), `@half = @[1/2]
FRA = { pattern = "pattern_solid.dds" color1 = "blue" }
FRA_white = { pattern = "pattern_solid.dds" color1 = "white" }
FRA_republic = { pattern = "pattern_solid.dds" color1 = red }
FRA_absolute = { pattern = "pattern_solid.dds" sub = { parent = "FRA" } }
NED = { pattern = "pattern_solid.dds" }
`)
	writeFile(t, filepath.Join(mm, "common/flag_definitions/f.txt"), `FRA = {
	flag_definition = { coa = FRA priority = 1 }
	flag_definition = { coa = FRA_white priority = 3 trigger = { coa_def_absolutism_age_5_trigger = yes } }
	flag_definition = { coa = FRA_absolute priority = 10 trigger = { coa_def_absolute_monarchy_trigger = yes } }
	flag_definition = { coa = FRA_republic priority = 100 trigger = { coa_def_republic_trigger = yes } }
	flag_definition = { coa = FRA_republic priority = 500 trigger = { has_unknown_thing = yes } }
	flag_definition = { coa = list "template" priority = 900 }
}
`)
	writeFile(t, filepath.Join(mm, "common/named_colors/c.txt"), "colors = { red = hsv360 { 358 85 52 } }\n")
	f := LoadFlags(game, nil)
	cases := []struct {
		c    *Country
		date string
		want string
	}{
		{&Country{Tag: "FRA", Flag: "FRA", Government: "monarchy"}, "1813.1.1", "FRA_white"},
		{&Country{Tag: "FRA", Flag: "FRA", Government: "monarchy"}, "1500.1.1", "FRA"},
		{&Country{Tag: "FRA", Flag: "FRA", Government: "republic"}, "1813.1.1", "FRA_republic"},
		{&Country{Tag: "FRA", Flag: "FRA", Government: "monarchy", Reforms: []string{"centralization_of_power_act"}}, "1813.1.1", "FRA_absolute"},
		{&Country{Tag: "NED", Flag: "NED"}, "1813.1.1", "NED"},
		{&Country{Tag: "XYZ", Flag: "XYZ"}, "1813.1.1", ""},
	}
	for _, tc := range cases {
		if got, _ := f.FlagFor(tc.c, tc.date); got != tc.want {
			t.Errorf("%s %s %v: got %q, want %q", tc.c.Tag, tc.c.Government, tc.date, got, tc.want)
		}
	}
	if f.Colors["red"] == nil {
		t.Error("named colour red not read")
	}
	if b := f.Coas["FRA_absolute"].Body(); b[0] != '{' {
		t.Errorf("body %q", b)
	}
	if n := len(f.Files[0].Items); n != 6 {
		t.Errorf("items %d, want 6 (1 variable, 5 flags)", n)
	}
}
