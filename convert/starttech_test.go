package convert

import (
	"os"
	"regexp"
	"testing"
)

// Every name in vanillaStartTechs must be a Victoria 3 technology: a wrong one
// is not given to anybody. The technology table lists all of era 1.
func TestVanillaStartTechsExist(t *testing.T) {
	b, err := os.ReadFile("../data/official/tech_setup.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, tech := range vanillaStartTechs {
		if !regexp.MustCompile(`(?m)^\s*` + tech + `\s*=\s*\d`).Match(b) {
			t.Errorf("%s is not in the technology table", tech)
		}
	}
}
