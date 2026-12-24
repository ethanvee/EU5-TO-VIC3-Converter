package output

import (
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/v3"
)

func TestStateLiteracy(t *testing.T) {
	cc := &convert.Country{Tag: "AAA", Literacy: 60}
	regions := map[string]map[string]*convert.RegionState{
		"S1": {"AAA": {Total: 1000, Literacy: 90}},
		"S2": {"AAA": {Total: 3000, Literacy: 50}},
		"S3": {"AAA": {Total: 1000, Literacy: -1}},
	}
	ls := stateLiteracy(cc, []string{"S1", "S2", "S3"}, regions)
	avg := (1000*ls[0] + 3000*ls[1] + 1000*ls[2]) / 5000
	if math.Abs(avg-60) > 0.1 {
		t.Fatalf("country average %.2f, want 60 (%v)", avg, ls)
	}
	if !(ls[0] > ls[2] && ls[2] > ls[1]) {
		t.Fatalf("states lost their order: %v", ls)
	}
	cc.Literacy = 99
	ls = stateLiteracy(cc, []string{"S1", "S2", "S3"}, regions)
	for _, l := range ls {
		if l > 100 {
			t.Fatalf("over 100: %v", ls)
		}
	}
}

// The schools, their law and the technologies already give education access; the
// legacy is what is missing for EU5's literacy.
func TestEducationAccess(t *testing.T) {
	game := &v3.Game{Dir: gameFiles(t, map[string]string{
		"common/laws/01_education_system.txt": `law_religious_schools = {
	group = lawgroup_education_system
	institution = institution_schools
	institution_modifier = { state_conversion_mult = 0.2 state_education_access_add = 0.1 }
}
law_private_schools = {
	group = lawgroup_education_system
	modifier = { country_institution_cost_institution_schools_mult = -0.4 }
	institution = institution_schools
	institution_modifier = { state_education_access_wealth_add = 0.005 }
}
law_terakoya = {
	group = lawgroup_education_system
	modifier = { state_education_access_add = 0.25 }
}
`,
		"common/technology/technologies/30_society.txt": `rationalism = {
	era = era_1
	modifier = { country_institution_schools_max_investment_add = 1 state_education_access_wealth_add = 0.01 }
}
academia = {
	era = era_1
	modifier = { state_education_access_wealth_add = 0.005 }
}
empiricism = {
	era = era_1
	modifier = { country_influence_mult = 0.25 state_education_access_wealth_add = 0.005 }
}
urbanization = {
	era = era_1
	modifier = { state_tax_capacity_add = 5 }
}
`,
		"common/scripted_effects/00_starting_inventions.txt": `effect_starting_technology_tier_4_tech = {
	add_technology_researched = rationalism
	add_technology_researched = urbanization
}
`})}
	wr := &writer{w: &convert.World{Game: game}}
	all := map[string]bool{"rationalism": true, "academia": true, "empiricism": true, "urbanization": true}
	for _, c := range []struct {
		what   string
		cc     *convert.Country
		access float64
		legacy int // for a state where 58% of the people can read
	}{
		{"nothing", &convert.Country{Techs: map[string]bool{}}, 0, 60},
		{"schools", &convert.Country{Techs: map[string]bool{"urbanization": true}, Laws: []string{"law_religious_schools"}, Institutions: map[string]int{"institution_schools": 2}}, 0.2, 40},
		{"private schools", &convert.Country{Techs: map[string]bool{}, Laws: []string{"law_private_schools"}, Institutions: map[string]int{"institution_schools": 2}}, 0.1, 50},
		{"a law of its own", &convert.Country{Techs: map[string]bool{}, Laws: []string{"law_terakoya"}}, 0.25, 35},
		{"technologies", &convert.Country{Techs: all}, 0.2, 40},
		{"technologies given as extras", &convert.Country{Techs: map[string]bool{"rationalism": true}, ExtraTechs: []string{"academia"}}, 0.15, 45},
		{"technologies of a tier", &convert.Country{Kind: "converted", TechTier: 4, ExtraTechs: []string{"academia"}}, 0.15, 45},
		{"almost enough", &convert.Country{Techs: map[string]bool{"rationalism": true, "academia": true}, Laws: []string{"law_religious_schools"}, Institutions: map[string]int{"institution_schools": 4}}, 0.55, 5},
		{"schools and technologies", &convert.Country{Techs: all, Laws: []string{"law_religious_schools"}, Institutions: map[string]int{"institution_schools": 4}}, 0.6, 0},
	} {
		got := wr.educationAccess(c.cc)
		if math.Abs(got-c.access) > 1e-9 {
			t.Errorf("%s: education access %.3f, want %.3f", c.what, got, c.access)
		}
		if l := educationLegacy(58, got); l != c.legacy {
			t.Errorf("%s: legacy %d, want %d", c.what, l, c.legacy)
		}
	}
}

// literacyGame are the passages of the game's files that LiteracyEffects changes.
var literacyGame = map[string]string{
	codeModifiers: `# all global modifiers
base_values = {
	country_weekly_innovation_max_add = 50
	state_expected_sol_from_literacy = 5
}
country_literacy_rate = {
	country_weekly_innovation_max_add = 150
}
`,
	movementFiles[0]: `movement_labor = {
	pop_support_weight = {
		multiply = { # Illiterate pops participate at 1/10 the rate of fully literate pops
			desc = "POP_LITERACY"
			value = literacy_rate
			add = 0.10
		}
	}
}
movement_royalist_absolutist = {
	pop_support_weight = {
		multiply = {
			desc = "POP_LITERACY"
			value = literacy_rate
			add = 0.2
			max = 0.7 # Starts more powerful but caps out early
		}
	}
	additional_radicalism_factors = {
		multiply = {
			value = owner.modifier:state_expected_sol_from_literacy
			multiply = 0.10
			add = 0.5
		}
	}
}
`,
	movementFiles[1]: `movement_minority_rights = { multiply = { desc = "POP_LITERACY" value = literacy_rate add = 0.15 } }
`,
	movementFiles[2]: `movement_orleanist = { multiply = { desc = "POP_LITERACY" value = literacy_rate add = 0.10 } }
`,
	movementFiles[3]: `movement_slave_revolt = { multiply = { desc = "POP_LITERACY" value = literacy_rate add = 0.50 max = 1.1 } }
`,
	movementValues: `average_german_fervor = {
	add = cu:north_german.culture_current_fervor
}
movement_radicalism_lack_of_suffrage = {
	multiply = {
		value = owner.modifier:state_expected_sol_from_literacy
		multiply = 0.10
		add = 0.5
	}
}
`,
	gameDefines: `NCharacters = {
	AGITATOR_EXPECTED_SPAWN_INTERVAL_0_LITERACY = 12 # At 0% literacy, once every this many years
	AGITATOR_EXPECTED_SPAWN_INTERVAL_100_LITERACY = 2 # At 100% literacy
}
`,
	aiDefines: `NAI = {
	MONEY_SPENDING_INNOVATION_DESIRED_THRESHOLD = 1.0 # worse than this is important to improve
	MONEY_SPENDING_INNOVATION_EXCESSIVE_THRESHOLD = 1.25 # at least this is nice to have
}
`,
}

// literacyMod writes the changed rules; before are files the mod has already.
func literacyMod(t *testing.T, readers float64, game, before map[string]string) (read func(string) string, files []string, log string) {
	t.Helper()
	var lines []string
	wr := &writer{root: gameFiles(t, before), w: &convert.World{Game: &v3.Game{Dir: gameFiles(t, game)}, Readers: readers},
		logf: func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }}
	if err := wr.literacyEffects(); err != nil {
		t.Fatal(err)
	}
	filepath.WalkDir(wr.root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(wr.root, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(wr.root, filepath.FromSlash(rel)))
		return squeeze(strings.TrimPrefix(string(b), bom))
	}, files, strings.Join(lines, "\n")
}

const (
	ownWeight  = "common/script_values/zz_eu5tovic3_literacy.txt"
	ownDefines = "common/defines/zz_eu5tovic3_literacy.txt"
)

func TestLiteracyEffects(t *testing.T) {
	read, files, log := literacyMod(t, 0.8, literacyGame, nil)
	for rel, want := range map[string]string{
		codeModifiers: "# all global modifiers base_values = { country_weekly_innovation_max_add = 50 state_expected_sol_from_literacy = 1.25 # 5 in the normal game (EU5 to Victoria 3 converter) } " +
			"country_literacy_rate = { country_weekly_innovation_max_add = 150 }",
		movementFiles[0]: "movement_labor = { pop_support_weight = { multiply = { # Illiterate pops participate at 1/10 the rate of fully literate pops " +
			`desc = "POP_LITERACY" value = literacy_rate multiply = eu5tovic3_literacy_weight add = 0.10 } } } ` +
			`movement_royalist_absolutist = { pop_support_weight = { multiply = { desc = "POP_LITERACY" value = literacy_rate multiply = eu5tovic3_literacy_weight add = 0.2 max = 0.7 # Starts more powerful but caps out early } } ` +
			"additional_radicalism_factors = { multiply = { value = owner.modifier:state_expected_sol_from_literacy add = 3.75 multiply = 0.10 add = 0.5 } } }",
		movementFiles[1]: `movement_minority_rights = { multiply = { desc = "POP_LITERACY" value = literacy_rate multiply = eu5tovic3_literacy_weight add = 0.15 } }`,
		movementFiles[2]: `movement_orleanist = { multiply = { desc = "POP_LITERACY" value = literacy_rate multiply = eu5tovic3_literacy_weight add = 0.10 } }`,
		movementFiles[3]: `movement_slave_revolt = { multiply = { desc = "POP_LITERACY" value = literacy_rate multiply = eu5tovic3_literacy_weight add = 0.50 max = 1.1 } }`,
		movementValues: "average_german_fervor = { add = cu:north_german.culture_current_fervor } " +
			"movement_radicalism_lack_of_suffrage = { multiply = { value = owner.modifier:state_expected_sol_from_literacy add = 3.75 multiply = 0.10 add = 0.5 } }",
		ownDefines: "# LiteracyEffects = adapted (EU5 to Victoria 3 converter) " +
			"NCharacters = { AGITATOR_EXPECTED_SPAWN_INTERVAL_100_LITERACY = 8.25 # 2 in the normal game } " +
			"NAI = { MONEY_SPENDING_INNOVATION_DESIRED_THRESHOLD = 0.56 # 1 in the normal game MONEY_SPENDING_INNOVATION_EXCESSIVE_THRESHOLD = 0.70 # 1.25 in the normal game }",
	} {
		if got := read(rel); got != want {
			t.Errorf("%s\n got %s\nwant %s", rel, got, want)
		}
	}
	// 20% of the 80% until 1856, all of it from 1916
	if got, want := read(ownWeight), "eu5tovic3_literacy_weight = { value = year subtract = 1836 multiply = 0.01250 min = 0.25000 max = 1 }"; !strings.HasSuffix(got, want) {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if len(files) != 8 {
		t.Errorf("files: %v", files)
	}
	if !strings.Contains(log, "80% of the people can read at the start, 20% in a normal game") || !strings.Contains(log, "expectations, political movements, agitators, the computer's universities.") {
		t.Errorf("log: %s", log)
	}
}

// The closer to the normal game, the less changes.
func TestLiteracyEffectsFewReaders(t *testing.T) {
	read, files, _ := literacyMod(t, 0.25, literacyGame, nil)
	if got := read(codeModifiers); !strings.Contains(got, "state_expected_sol_from_literacy = 4 #") {
		t.Error(got)
	}
	if got := read(ownWeight); !strings.Contains(got, "multiply = 0.04000 min = 0.80000 max = 1") {
		t.Error(got)
	}
	if len(files) != 7 || slices.Contains(files, ownDefines) {
		t.Errorf("no other numbers for agitators and universities under 30%%: %v", files)
	}
	for _, readers := range []float64{0, 0.1, normalReaders} {
		if _, files, log := literacyMod(t, readers, literacyGame, nil); len(files) > 0 || log != "" {
			t.Errorf("%.2f: %v %s", readers, files, log)
		}
	}
}

// The unifications have changed one of the files before.
func TestLiteracyEffectsAfterEvents(t *testing.T) {
	read, _, _ := literacyMod(t, 0.8, literacyGame, map[string]string{movementValues: strings.Replace(literacyGame[movementValues], "cu:north_german", "cu:eu5_saxon", 1)})
	if got := read(movementValues); !strings.Contains(got, "add = cu:eu5_saxon.culture_current_fervor") || !strings.Contains(got, "add = 3.75") {
		t.Error(got)
	}
}

// Files of another version of the game: only what fits is changed.
func TestLiteracyEffectsOtherGame(t *testing.T) {
	for _, c := range []struct {
		file, from, to string
		what           string
		missing        []string // files that don't come into the mod
		files          int
	}{
		{movementValues, "state_expected_sol_from_literacy", "x", "expectations", []string{codeModifiers, movementValues}, 6},
		{codeModifiers, "state_expected_sol_from_literacy", "x", "expectations", []string{codeModifiers, movementValues}, 6},
		{movementFiles[2], "POP_LITERACY", "POP_READING", "political movements", []string{ownWeight, movementFiles[1], movementFiles[3]}, 4},
		{gameDefines, "NCharacters", "NPeople", "agitators", nil, 8},
		{aiDefines, "EXCESSIVE", "OTHER", "the computer's universities", nil, 8},
	} {
		game := maps.Clone(literacyGame)
		game[c.file] = strings.ReplaceAll(game[c.file], c.from, c.to)
		read, files, log := literacyMod(t, 0.8, game, nil)
		if !strings.Contains(log, "Literacy effects: "+c.what+" stay as in the normal game") {
			t.Errorf("%s: log %s", c.file, log)
		}
		for _, f := range c.missing {
			if slices.Contains(files, f) {
				t.Errorf("%s: %s is in the mod", c.file, f)
			}
		}
		if len(files) != c.files {
			t.Errorf("%s: %d files, want %d: %v", c.file, len(files), c.files, files)
		}
		if strings.Contains(read(movementFiles[0]), "add = 3.75") != (c.what != "expectations") {
			t.Errorf("%s: %s", c.file, read(movementFiles[0]))
		}
		if d := read(ownDefines); strings.Contains(d, "AGITATOR") == (c.what == "agitators") || strings.Contains(d, "NAI") == (c.what == "the computer's universities") {
			t.Errorf("%s: %s", c.file, d)
		}
	}
}
