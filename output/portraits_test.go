package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNakedTrigger(t *testing.T) {
	game := t.TempDir()
	dir := filepath.Join(game, "common", "scripted_triggers")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	vanilla := "# comment { }\nother_trigger = { always = no }\nshould_be_naked_trigger = {\n\tscope:pop ?= { culture = cu:x }\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "00_portraits.txt"), []byte(vanilla), 0o644); err != nil {
		t.Fatal(err)
	}
	file, text, err := nakedTrigger(game, []string{"eu5_ck3_adamites"})
	if err != nil {
		t.Fatal(err)
	}
	if file != "00_portraits.txt" || !strings.HasPrefix(text, bom) {
		t.Fatalf("file %q, starts with BOM: %v", file, strings.HasPrefix(text, bom))
	}
	for _, want := range []string{"other_trigger = { always = no }", "culture = cu:x", "religion = rel:eu5_ck3_adamites", "OR = {"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if _, _, err := nakedTrigger(t.TempDir(), []string{"x"}); err == nil {
		t.Error("no error without the vanilla trigger")
	}
}
