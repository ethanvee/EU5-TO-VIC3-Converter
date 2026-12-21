package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eu5tovic3/convert"
)

func TestCharactersFile(t *testing.T) {
	root := t.TempDir()
	wr := &writer{root: root, logf: func(string, ...any) {}, w: &convert.World{Characters: map[string][]*convert.CharacterOut{
		"AAA": {{FirstName: "eu5_ann", Ruler: true, LeadsIG: "ig_devout"}, {FirstName: "eu5_max", LastName: "eu5_capet", General: true, Rank: "commander_rank_1"}},
	}}}
	if err := wr.characters(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "common", "history", "characters", "99_eu5tovic3_characters.txt"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"\t\t\tfirst_name = eu5_ann\n\t\t\truler = yes\n\t\t\tinterest_group = ig_devout\n\t\t\tig_leader = yes\n",
		"\t\t\tfirst_name = eu5_max\n\t\t\tlast_name = eu5_capet\n\t\t\tis_general = yes\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing:\n%s\nin:\n%s", want, s)
		}
	}
	if strings.Count(s, "ig_leader") != 1 || strings.Count(s, "last_name") != 1 {
		t.Errorf("a leader or surname too many:\n%s", s)
	}
}
