package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The trained economic AI of the Vic3 AI project (Documents/Paradox Interactive/
// Victoria 3/vic3_ai_project): an evolution strategy tunes the AI's construction
// defines, wanted construction output, building group weights and technology
// weights in a simulator of the Victoria 3 economy. WriteTrainedAI puts the best
// parameters found so far (results/best.json) into the converted mod, the same way
// the project's export_mod.py builds its "Trained Economic AI" mod. In the
// project's "Test converted world" runs (100 simulated years) the converted world
// with the trained AI had half the people below standard of living 5 and more than
// twice the GDP of the same world with the vanilla AI.

type trainedBest struct {
	Score      float64            `json:"score"`
	Vanilla    float64            `json:"vanilla_score"`
	Generation int                `json:"generation"`
	Hours      float64            `json:"train_hours"`
	Params     map[string]float64 `json:"params"`
}

var trainedDefines = []string{
	"PRODUCTION_BUILDING_BASE_VALUE",
	"PRODUCTION_BUILDING_GOODS_PROFIT_FACTOR",
	"PRODUCTION_BUILDING_GOODS_DEFICIT_FACTOR",
	"PRODUCTION_BUILDING_PRODUCED_VALUE_FACTOR",
	"PRODUCTION_BUILDING_OUTPUT_HIGH_PRICE_FACTOR",
	"PRODUCTION_BUILDING_OUTPUT_LOW_PRICE_FACTOR",
	"PRODUCTION_BUILDING_OUTPUT_NEEDED_INDUSTRIAL_GOODS_FACTOR",
	"PRODUCTION_BUILDING_OUTPUT_WANTED_INDUSTRIAL_GOODS_FACTOR",
	"PRODUCTION_BUILDING_NO_AVAILABLE_WORKFORCE_FACTOR",
	"PRODUCTION_BUILDING_REDUCE_SHORTAGE_MULT",
	"PRODUCTION_BUILDING_INCREASE_SHORTAGE_MULT",
	"PRODUCTION_BUILDING_OTHER_BUILDING_TYPES_UNDER_CONSTRUCTION_DIV",
	"CONSTRUCTION_MAX_NUM_PRODUCTION_BUILDING_CONSTRUCTIONS_BASE",
	"CONSTRUCTION_MAX_NUM_PRODUCTION_BUILDING_CONSTRUCTIONS_SCALED",
	"CONSTRUCTION_DEBT_PAUSE",
	"TECH_COST_PENALTY_FACTOR",
}

var trainedGroups = []struct {
	param  string
	groups []string
}{
	{"BGW_light_industry", []string{"bg_light_industry"}},
	{"BGW_heavy_industry", []string{"bg_heavy_industry", "bg_power"}},
	{"BGW_agriculture", []string{"bg_agriculture", "bg_staple_crops", "bg_ranching"}},
	{"BGW_plantations", []string{"bg_plantations", "bg_rubber"}},
	{"BGW_mining", []string{"bg_mining", "bg_oil_extraction"}},
	{"BGW_logging_fishing", []string{"bg_logging", "bg_fishing", "bg_whaling"}},
	{"BGW_infrastructure", []string{"bg_private_infrastructure"}},
	{"BGW_technology", []string{"bg_technology"}},
	{"BGW_military_industry", []string{"bg_military_industry", "bg_ship_construction"}},
}

func fmtParam(x float64) string {
	if x >= 100 || x <= -100 {
		return strconv.FormatFloat(x, 'f', 0, 64)
	}
	if x == 0 {
		return "0"
	}
	s := strconv.FormatFloat(x, 'f', 4, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

// matchBrace returns the index of the brace closing the one at open (comments and strings skipped).
func matchBrace(t string, open int) int {
	depth, inStr := 0, false
	for i := open; i < len(t); i++ {
		switch ch := t[i]; {
		case ch == '"':
			inStr = !inStr
		case inStr:
		case ch == '#':
			if nl := strings.IndexByte(t[i:], '\n'); nl >= 0 {
				i += nl
			} else {
				return -1
			}
		case ch == '{':
			depth++
		case ch == '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// FindTrainedAI returns results/best.json of the Vic3 AI project, or "".
// setting: "auto" (the project in <Documents>/Paradox Interactive/Victoria 3), "off",
// or a folder (the project folder or its results folder) or the best.json itself.
func FindTrainedAI(setting, documents string) string {
	s := strings.TrimSpace(setting)
	if strings.EqualFold(s, "off") || strings.EqualFold(s, "no") || strings.EqualFold(s, "vanilla") {
		return ""
	}
	var cands []string
	if s == "" || strings.EqualFold(s, "auto") || strings.EqualFold(s, "on") || strings.EqualFold(s, "yes") {
		cands = []string{filepath.Join(documents, "Paradox Interactive", "Victoria 3", "vic3_ai_project", "results", "best.json")}
	} else {
		cands = []string{s, filepath.Join(s, "best.json"), filepath.Join(s, "results", "best.json")}
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// WriteTrainedAI writes the trained AI parameters into the mod at root.
// vic3Install is the Victoria 3 install folder (with game/ inside).
func WriteTrainedAI(root, bestPath, vic3Install string) (string, error) {
	raw, err := os.ReadFile(bestPath)
	if err != nil {
		return "", err
	}
	var best trainedBest
	if err := json.Unmarshal(raw, &best); err != nil {
		return "", fmt.Errorf("%s: %w", bestPath, err)
	}
	p := best.Params
	for _, k := range append(append([]string{}, trainedDefines...), "WCO_INVEST_DIVISOR", "WCO_INCOME_DIVISOR", "WCO_POP_DIVISOR") {
		if _, ok := p[k]; !ok {
			return "", fmt.Errorf("%s has no %s (different trainer version?)", bestPath, k)
		}
	}
	write := func(rel, text string) error {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(bom+text), 0o644)
	}
	// 1. construction-scoring defines
	var d strings.Builder
	fmt.Fprintf(&d, "# Trained economic AI (Vic3 AI project, generation %d, %.1f h, score %.3f vs vanilla %.3f)\nNAI = {\n",
		best.Generation, best.Hours, best.Score, best.Vanilla)
	for _, k := range trainedDefines {
		fmt.Fprintf(&d, "\t%s = %s\n", k, fmtParam(p[k]))
	}
	fmt.Fprintf(&d, "\tCONSTRUCTION_DEBT_RESUME = %s\n}\n", fmtParam(p["CONSTRUCTION_DEBT_PAUSE"]*0.5))
	if err := write("common/defines/zz_eu5tovic3_trained_ai.txt", d.String()); err != nil {
		return "", err
	}
	// 2. default AI strategy: wanted construction output and building group weights
	game := filepath.Join(vic3Install, "game")
	if _, err := os.Stat(filepath.Join(game, "common")); err != nil {
		game = vic3Install
	}
	notes := []string{}
	// the mod may have changed a file already (historical events)
	read := func(rel string) ([]byte, error) {
		if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			return b, nil
		}
		return os.ReadFile(filepath.Join(game, filepath.FromSlash(rel)))
	}
	src, err := read("common/ai_strategies/00_default_strategy.txt")
	if err != nil {
		return "", err
	}
	text := strings.TrimPrefix(string(src), bom)
	loc := regexp.MustCompile(`(?m)^ai_strategy_default\s*=\s*\{`).FindStringIndex(text)
	if loc == nil {
		return "", fmt.Errorf("ai_strategy_default not found in the game files (game version changed?)")
	}
	a := loc[1] - 1
	b := matchBrace(text, a)
	if b < 0 {
		return "", fmt.Errorf("ai_strategy_default: unbalanced braces")
	}
	blk := text[a : b+1]
	for _, r := range []struct{ pat, param string }{
		{`divide = 750(\s*#[^\n]*investment pool)`, "WCO_INVEST_DIVISOR"},
		{`divide = 5000(\s*#[^\n]*income)`, "WCO_INCOME_DIVISOR"},
		{`divide = 2000000(\s*#[^\n]*population)`, "WCO_POP_DIVISOR"},
	} {
		re := regexp.MustCompile(r.pat)
		if m := re.FindStringSubmatchIndex(blk); m != nil {
			blk = blk[:m[0]] + "divide = " + fmtParam(p[r.param]) + blk[m[2]:m[3]] + blk[m[1]:]
		} else {
			notes = append(notes, r.param+" not found")
		}
	}
	if gm := regexp.MustCompile(`building_group_weights\s*=\s*\{`).FindStringIndex(blk); gm != nil {
		ga := gm[1] - 1
		gb := matchBrace(blk, ga)
		var body []string
		for _, g := range trainedGroups {
			if v, ok := p[g.param]; ok {
				for _, grp := range g.groups {
					body = append(body, fmt.Sprintf("\t\t%s = %s", grp, fmtParam(v)))
				}
			}
		}
		blk = blk[:ga] + "{\n" + strings.Join(body, "\n") + "\n\t}" + blk[gb+1:]
	} else {
		notes = append(notes, "building_group_weights not found")
	}
	if err := write("common/ai_strategies/00_default_strategy.txt", text[:a]+blk+text[b+1:]); err != nil {
		return "", err
	}
	// 3. technology AI weights per category
	tdir := filepath.Join(game, "common", "technology", "technologies")
	files, _ := filepath.Glob(filepath.Join(tdir, "*.txt"))
	sort.Strings(files)
	head := regexp.MustCompile(`(?m)^([A-Za-z0-9_\-]+)\s*=\s*\{`)
	catRe := regexp.MustCompile(`\bcategory\s*=\s*(\w+)`)
	aiRe := regexp.MustCompile(`\bai_weight\s*=\s*\{`)
	reweighted := 0
	for _, f := range files {
		raw, err := read("common/technology/technologies/" + filepath.Base(f))
		if err != nil {
			continue
		}
		t := strings.TrimPrefix(string(raw), bom)
		var out strings.Builder
		pos, changed := 0, 0
		for _, m := range head.FindAllStringIndex(t, -1) {
			if m[0] < pos {
				continue
			}
			end := matchBrace(t, m[1]-1)
			if end < 0 {
				break
			}
			tb := t[m[0] : end+1]
			mult := 1.0
			if cm := catRe.FindStringSubmatch(tb); cm != nil {
				if v, ok := p["TECHW_"+cm[1]]; ok {
					mult = v
				}
			}
			if am := aiRe.FindStringIndex(tb); am != nil && (mult > 1.000001 || mult < 0.999999) {
				ab := matchBrace(tb, am[1]-1)
				if ab > 0 {
					tb = tb[:ab] + "\t\tmultiply = " + fmtParam(mult) + " # trained category weight\n\t" + tb[ab:]
					changed++
				}
			}
			out.WriteString(t[pos:m[0]])
			out.WriteString(tb)
			pos = end + 1
		}
		out.WriteString(t[pos:])
		if changed > 0 {
			if err := write("common/technology/technologies/"+filepath.Base(f), out.String()); err != nil {
				return "", err
			}
			reweighted += changed
		}
	}
	msg := fmt.Sprintf("generation %d, %.1f h of training, score %.3f vs vanilla %.3f; %d technologies reweighted",
		best.Generation, best.Hours, best.Score, best.Vanilla, reweighted)
	if len(notes) > 0 {
		msg += " (" + strings.Join(notes, ", ") + ")"
	}
	return msg, nil
}
