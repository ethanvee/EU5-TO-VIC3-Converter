package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteTrainedAI(t *testing.T) {
	best := "/mnt/user-data/uploads/Paradox Interactive/Victoria 3/vic3_ai_project/results/best.json"
	game := "/home/claude/ai/game"
	if _, err := os.Stat(best); err != nil {
		t.Skip("no best.json")
	}
	root := t.TempDir()
	msg, err := WriteTrainedAI(root, best, game)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(msg)
	b, _ := os.ReadFile(filepath.Join(root, "common/defines/zz_eu5tovic3_trained_ai.txt"))
	if !strings.Contains(string(b), "CONSTRUCTION_DEBT_PAUSE") {
		t.Fatal(string(b))
	}
	s, _ := os.ReadFile(filepath.Join(root, "common/ai_strategies/00_default_strategy.txt"))
	if !strings.Contains(string(s), "bg_light_industry = ") {
		t.Fatal("no group weights")
	}
}
