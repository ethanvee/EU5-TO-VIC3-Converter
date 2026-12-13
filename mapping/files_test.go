package mapping

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinks(t *testing.T) {
	p := filepath.Join(t.TempDir(), "m.txt")
	os.WriteFile(p, []byte("@g = \"eu5group = a eu5group = b\"\nlink = { vic3 = x @g region = R } # c\nlink = { vic3 = y eu5 = z }\n"), 0o644)
	ls, err := LoadLinks(p)
	if err != nil || len(ls) != 2 || len(ls[0].Vals["eu5group"]) != 2 || ls[0].Get("region") != "R" || ls[1].Get("eu5") != "z" {
		t.Fatalf("%v %+v", err, ls)
	}
	kv := filepath.Join(t.TempDir(), "c.txt")
	os.WriteFile(kv, []byte("\ufeffA = \"b c\" # x\nD=e\n"), 0o644)
	m, _ := LoadKV(kv)
	if m["A"] != "b c" || m["D"] != "e" {
		t.Fatal(m)
	}
}
