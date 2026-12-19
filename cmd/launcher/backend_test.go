package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreSettingsKeepsComments(t *testing.T) {
	dir := t.TempDir()
	cfgPath = filepath.Join(dir, "configuration.txt")
	orig := "# comment\r\nSaveGame = \"old.eu5\"\r\n# PopulationMode = eu5\r\nOther = 1\r\n"
	if err := os.WriteFile(cfgPath, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	err := storeSettings(clean(map[string]string{"SaveGame": `C:\saves\new "x".eu5`, "PopulationMode": "blend", "Bogus": "1"}))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(cfgPath)
	got := string(b)
	for _, want := range []string{"# comment\r\n", "SaveGame = \"C:\\saves\\new x.eu5\"\r\n", "# PopulationMode = eu5\r\n",
		"Other = 1\r\n", "# Set by EU5ToVic3Launcher\r\nPopulationMode = blend\r\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Bogus") {
		t.Error("unknown key written")
	}
	s := loadSettings()
	if s["SaveGame"] != `C:\saves\new x.eu5` || s["PopulationMode"] != "blend" {
		t.Errorf("loadSettings = %v", s)
	}
}

func TestSuggestModName(t *testing.T) {
	cases := []struct {
		si   saveInfo
		want string
	}{
		{saveInfo{Date: "1612.3.1", Name: "My Game"}, "EU5_My_Game_1612"},
		{saveInfo{Date: "1612.3.1", Name: "Rome!"}, "EU5_Rome__1612"}, // same as the web page
		{saveInfo{Date: "1612.3.1", Name: "1612"}, "EU5_1612"},
		{saveInfo{Path: filepath.Join("x", "autosave.EU5")}, "EU5_autosave"},
	}
	for _, c := range cases {
		if got := suggestModName(c.si); got != c.want {
			t.Errorf("suggestModName(%+v) = %q, want %q", c.si, got, c.want)
		}
	}
	if h := modNameHint("A b"); !strings.Contains(h, "Folder: A_b") {
		t.Errorf("modNameHint = %q", h)
	}
}

func TestListSavesNewestFirst(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.eu5")
	newer := filepath.Join(dir, "new.eu5")
	os.WriteFile(old, []byte("SAV\n date=1500.1.1\n playthrough_name=\"P\"\n version=\"1.0.5\"\n"), 0o644)
	os.WriteFile(newer, []byte("PK\x03\x04"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o644)
	past := time.Now().Add(-time.Hour)
	os.Chtimes(old, past, past)
	saves, ok := listSaves(dir)
	if !ok || len(saves) != 2 {
		t.Fatalf("listSaves = %v, %v", saves, ok)
	}
	if saves[0].File != "new.eu5" || saves[0].Kind != "compressed" {
		t.Errorf("first = %+v", saves[0])
	}
	if s := saves[1]; s.Date != "1500.1.1" || s.Name != "P" || s.Version != "1.0.5" || s.Kind != "text" {
		t.Errorf("second = %+v", s)
	}
	if _, ok := listSaves(filepath.Join(dir, "missing")); ok {
		t.Error("missing folder reported as existing")
	}
}

func TestListEU5ModsOrder(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"zeta", "version2", "Alpha", "version10"} {
		os.Mkdir(filepath.Join(dir, d), 0o755)
	}
	var names []string
	for _, m := range listEU5Mods(dir) {
		names = append(names, m.Name)
	}
	if got := strings.Join(names, ","); got != "version10,version2,Alpha,zeta" {
		t.Errorf("order = %s", got)
	}
}

func TestParseArgs(t *testing.T) {
	web, dir := parseArgs([]string{"-dir", "C:\\x", "--web"})
	if !web || dir != "C:\\x" {
		t.Errorf("parseArgs = %v %q", web, dir)
	}
	web, dir = parseArgs([]string{"-dir=D"})
	if web || dir != "D" {
		t.Errorf("parseArgs = %v %q", web, dir)
	}
}
