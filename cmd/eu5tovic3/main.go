// Command eu5tovic3 converts a Europa Universalis V save into a Victoria 3 mod.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"eu5tovic3/ck3"
	"eu5tovic3/convert"
	"eu5tovic3/eu5"
	"eu5tovic3/mapping"
	"eu5tovic3/output"
	"eu5tovic3/v3"
	"eu5tovic3/vic3launcher"
	"eu5tovic3/winpaths"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// version: V1.0 is the rebuilt first version; every update adds 0.01 (V1.01, V1.02, ...).
const version = "1.24"

func main() {
	exeDir := "."
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	cfgPath := flag.String("config", filepath.Join(exeDir, "configuration.txt"), "configuration file")
	save := flag.String("save", "", "EU5 save game (.eu5)")
	eu5Dir := flag.String("eu5", "", "Europa Universalis V install folder")
	vic3Dir := flag.String("vic3", "", "Victoria 3 install folder")
	name := flag.String("name", "", "name of the output mod")
	pop := flag.String("pop", "", "population mode: eu5 (default) | blend | vanilla")
	minProv := flag.Int("minprovinces", -1, "merge countries owning fewer Victoria 3 provinces into a neighbour (0 = keep all)")
	outDir := flag.String("out", "", "output folder")
	dataDir := flag.String("data", filepath.Join(exeDir, "data"), "folder with mapping tables")
	eu5Mod := flag.String("eu5mod", "", "EU5 mod folder(s) the save uses, separated by ';' (\"none\" to disable; empty = automatic)")
	modsDir := flag.String("modsdir", "", "Victoria 3 mod folder to install into (default: Documents/Paradox Interactive/Victoria 3/mod)")
	mergeNatives := flag.String("mergenatives", "", "yes = one native nation per connected same-culture area")
	install := flag.Bool("install", false, "also copy the mod into Documents/Paradox Interactive/Victoria 3/mod")
	noPause := flag.Bool("nopause", false, "do not wait for Enter at the end")
	flag.Parse()

	logFile, _ := os.Create(filepath.Join(exeDir, "log.txt"))
	var out io.Writer = os.Stdout
	if logFile != nil {
		defer logFile.Close()
		out = io.MultiWriter(os.Stdout, logFile)
	}
	start := time.Now()
	logf := func(f string, a ...any) {
		fmt.Fprintf(out, "[%6.1fs] %s\n", time.Since(start).Seconds(), fmt.Sprintf(f, a...))
	}
	interactive := flag.NFlag() == 0 && !*noPause
	exit := func(code int) {
		if interactive && runtime.GOOS == "windows" {
			fmt.Println("\nPress Enter to close this window.")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
		os.Exit(code)
	}
	fail := func(f string, a ...any) {
		logf("ERROR: "+f, a...)
		exit(1)
	}

	logf("EU5 to Victoria 3 converter V%s", version)
	output.Version = version
	cfg, err := mapping.LoadKV(*cfgPath)
	if err != nil {
		logf("No configuration file at %s; using command line options only.", *cfgPath)
		cfg = map[string]string{}
	}
	get := func(flagVal, key, def string) string {
		if flagVal != "" {
			return flagVal
		}
		if v := strings.Trim(cfg[key], "\""); v != "" {
			return v
		}
		return def
	}
	savePath := get(*save, "SaveGame", "")
	if savePath == "" && flag.NArg() > 0 { // drag-and-drop onto the exe
		savePath = flag.Arg(0)
		interactive = true
	}
	if savePath == "" {
		fail("No save game given. Set SaveGame in configuration.txt, pass -save, or drag the .eu5 file onto the program.")
	}
	vic3Path := get(*vic3Dir, "Vic3Directory", `C:\Program Files (x86)\Steam\steamapps\common\Victoria 3`)
	eu5Path := get(*eu5Dir, "EU5Directory", `C:\Program Files (x86)\Steam\steamapps\common\Europa Universalis V`)
	popMode := strings.ToLower(get(*pop, "PopulationMode", "eu5"))
	rakaly := get("", "RakalyDLL", "rakaly.dll")
	if !filepath.IsAbs(rakaly) {
		rakaly = filepath.Join(exeDir, rakaly)
	}
	outPath := get(*outDir, "OutputDirectory", filepath.Join(exeDir, "output"))
	doInstall := *install || strings.EqualFold(cfg["InstallMod"], "yes")

	// Installs moved to another drive or Steam library: look them up instead of failing.
	if !winpaths.ValidGame(vic3Path) {
		if d := winpaths.FindGame(winpaths.Vic3Folder); d != "" {
			logf("Victoria 3 is not at %s; found it at %s.", vic3Path, d)
			vic3Path = d
		}
	}
	if !winpaths.ValidGame(eu5Path) {
		if d := winpaths.FindGame(winpaths.EU5Folder); d != "" {
			logf("EU5 is not at %s; found it at %s.", eu5Path, d)
			eu5Path = d
		}
	}

	logf("Save: %s", savePath)
	logf("Victoria 3: %s", vic3Path)
	logf("EU5: %s", eu5Path)

	// TabooSource: group (default) | eu5 | ck3 (see configuration.txt)
	tabooMode := strings.ToLower(get("", "TabooSource", "group"))
	if tabooMode != "eu5" && tabooMode != "ck3" {
		tabooMode = "group"
	}
	var ck3Data *ck3.Data
	if tabooMode == "ck3" {
		p := get("", "CK3SaveGame", "")
		if p == "" {
			fail("TabooSource is ck3 but no CK3 save is set (CK3SaveGame in configuration.txt).")
		}
		logf("CK3 save for taboos: %s", p)
		ct, err := eu5.ReadSaveTextOf("ck3", p, rakaly, logf)
		if err != nil {
			fail("cannot read the CK3 save: %v", err)
		}
		if ck3Data, err = ck3.Load(ct); err != nil {
			fail("%v", err)
		}
		ct = nil
		runtime.GC()
	}

	text, err := eu5.ReadSaveText(savePath, rakaly, logf)
	if err != nil {
		fail("%v", err)
	}
	save5, err := eu5.Load(text, logf)
	if err != nil {
		fail("%v", err)
	}
	text = nil
	runtime.GC()

	game, err := v3.Load(vic3Path, logf)
	if err != nil {
		fail("%v", err)
	}
	pm, err := mapping.LoadProvinceMapping(filepath.Join(*dataDir, "province_mapping.txt"))
	if err != nil {
		fail("cannot read province mapping: %v", err)
	}
	minCountry := 0 // off unless the user chooses it
	if v, err := strconv.Atoi(get("", "MinCountryProvinces", "0")); err == nil {
		minCountry = v
	}
	if *minProv >= 0 {
		minCountry = *minProv
	}
	modDirs := findEU5Mods(get(*eu5Mod, "EU5ModDirectory", ""), save5, logf)
	names := loadEU5Names(eu5Path, modDirs, logf)
	defs := eu5.LoadDefs(filepath.Join(eu5Path, "game"), modDirs)
	logf("Read %d EU5 culture and %d religion definitions.", len(defs.Cultures), len(defs.Religions))
	// EU5 "in_game" folders, the game first and the mod that wins last (as in LoadDefs)
	eu5Dirs := []string{filepath.Join(eu5Path, "game", "in_game")}
	for i := len(modDirs) - 1; i >= 0; i-- {
		eu5Dirs = append(eu5Dirs, filepath.Join(modDirs[i], "in_game"))
	}
	var unclothed map[string]bool
	if strings.ToLower(get("", "UnclothedPortraits", "on")) == "on" {
		unclothed = convert.UnclothedFaiths(*dataDir, eu5Dirs)
		logf("UnclothedPortraits = on: %d EU5 religions go unclothed.", len(unclothed))
	}
	var taboos *convert.Taboos
	if tabooMode != "group" {
		logf("Taboos: TabooSource = %s.", tabooMode)
		taboos = convert.LoadTaboos(*dataDir, eu5Dirs, tabooMode, ck3Data, logf)
	}

	econSize, err := strconv.ParseFloat(strings.TrimSpace(get("", "EconomySize", "1")), 64)
	if err != nil || econSize <= 0 {
		econSize = 1
	}
	legacyN, lerr := strconv.Atoi(strings.TrimSpace(get("", "GreatPowerLegacy", "8")))
	if lerr != nil || legacyN < 0 {
		legacyN = 0
	}
	world, err := convert.Convert(save5, game, pm, names, convert.Options{PopulationMode: popMode, DataDir: *dataDir, Defs: defs, MinCountryProvinces: minCountry,
		MergeNatives: strings.EqualFold(get(*mergeNatives, "MergeNativeNations", "no"), "yes"),
		Economy:      strings.ToLower(get("", "Economy", "eu5")), EconomySize: econSize, IndustryWeight: strings.ToLower(get("", "IndustryWeight", "tier")),
		WealthBase:        strings.ToLower(get("", "WealthBase", "economic")),
		Homelands:         strings.ToLower(get("", "Homelands", "eu5")),
		ColonyConversion:  strings.ToLower(get("", "ColonyConversion", "fading")),
		ArmySize:          strings.ToLower(get("", "ArmySize", "eu5")),
		Sailors:           strings.ToLower(get("", "Sailors", "fleets")),
		Canals:            strings.ToLower(get("", "Canals", "eu5")),
		Truces:            strings.ToLower(get("", "Truces", "eu5")),
		Unions:            strings.ToLower(get("", "Unions", "eu5")),
		Relations:         strings.ToLower(get("", "Relations", "eu5")),
		Taxation:          strings.ToLower(get("", "Taxation", "eu5")),
		SocietalValues:    strings.ToLower(get("", "SocietalValues", "weighted")),
		StartingTech:      strings.ToLower(get("", "StartingTech", "vanilla")),
		RulingGroups:      strings.ToLower(get("", "RulingGroups", "estates")),
		StrongCrown:       strings.ToLower(get("", "StrongCrown", "on")),
		Bureaucracy:       strings.ToLower(get("", "Bureaucracy", "enough")),
		ProductionMethods: strings.ToLower(get("", "ProductionMethods", "vanilla")),
		Universities:      strings.ToLower(get("", "Universities", "countries")),
		TradeCenters:      strings.ToLower(get("", "TradeCenters", "eu5")),
		StartingTrade:     strings.ToLower(get("", "StartingTrade", "needs")),
		TechRanking:       strings.ToLower(get("", "TechRanking", "size")),
		CK3Cultures:       strings.ToLower(get("", "CK3Cultures", "closest")),
		FormableCountries: strings.ToLower(get("", "FormableCountries", "eu5")),
		HolyRomanEmpire:   strings.ToLower(get("", "HolyRomanEmpire", "power_bloc")),
		HistoricalEvents:  strings.ToLower(get("", "HistoricalEvents", "adapted")),
		LiteracyEffects:   strings.ToLower(get("", "LiteracyEffects", "adapted")),
		SlaveryLaw:        strings.ToLower(get("", "SlaveryLaw", "slaves")),
		SlavePops:         strings.ToLower(get("", "SlavePops", "eu5")),
		WorkerLaws:        strings.ToLower(get("", "WorkerLaws", "eu5")),
		Bureaucrats:       strings.ToLower(get("", "Bureaucrats", "eu5")),
		Elections:         strings.ToLower(get("", "Elections", "eu5")),
		Unclothed:         unclothed,
		Cultures:          strings.ToLower(get("", "Cultures", "eu5")), CityNames: strings.ToLower(get("", "CityNames", "owner")),
		TabooSource: tabooMode, Taboos: taboos, AcceptedCultures: strings.ToLower(get("", "AcceptedCultures", "all")),
		UnownedLand: strings.ToLower(get("", "UnownedLand", "natives")),
		RankMode:    strings.ToLower(get("", "RankThresholds", "scaled")), GreatPowerLegacy: legacyN,
		CultureGoods: strings.ToLower(get("", "CultureGoods", "new"))}, logf)
	if err != nil {
		fail("%v", err)
	}

	if strings.EqualFold(get("", "Flags", "eu5"), "plain") {
		logf("Flags: plain flags in each country's colours (Flags = plain).")
	} else {
		world.Flags = eu5.LoadFlags(filepath.Join(eu5Path, "game"), modDirs)
		logf("Read %d EU5 flags (coats of arms).", len(world.Flags.Coas))
	}

	if probs := convert.Validate(world); len(probs) > 0 {
		logf("Validation found %d problems:", len(probs))
		for i, p := range probs {
			if i >= 40 {
				logf("  ... and %d more", len(probs)-40)
				break
			}
			logf("  - %s", p)
		}
	} else {
		logf("Validation passed: every province has one owner, all countries, cultures, religions and references exist.")
	}

	modName := get(*name, "OutputName", "")
	if modName == "" {
		base := strings.TrimSuffix(filepath.Base(savePath), filepath.Ext(savePath))
		modName = "EU5_" + base
	}
	modDir := sanitize(modName)
	display := fmt.Sprintf("EU5 Converted: %s (%s)", modName, save5.Date)
	root, err := output.WriteMod(world, outPath, modDir, display, logf)
	if err != nil {
		fail("writing mod: %v", err)
	}
	// the Vic3 AI project's trained economic AI, if it exists on this PC
	if best := output.FindTrainedAI(get("", "TrainedAI", "off"), documentsDir()); best != "" {
		if msg, err := output.WriteTrainedAI(root, best, vic3Path); err != nil {
			logf("Trained AI: not used (%v).", err)
		} else {
			logf("Trained AI: the AI plays with the parameters of your Vic3 AI project (%s): %s.", best, msg)
		}
	} else if !strings.EqualFold(get("", "TrainedAI", "off"), "off") {
		logf("Trained AI: no Vic3 AI project found (Documents/Paradox Interactive/Victoria 3/vic3_ai_project/results/best.json); the vanilla AI plays.")
	}
	reportPath := filepath.Join(outPath, modDir+"_report.txt")
	os.WriteFile(reportPath, []byte(strings.Join(world.Report, "\n")+"\n"), 0o644)
	logf("Mapping report: %s", reportPath)

	enabled := false
	if doInstall {
		if dst, err := installMod(root, modDir, get(*modsDir, "V3ModDirectory", "")); err != nil {
			logf("Could not install the mod automatically: %v", err)
		} else {
			logf("Installed the mod to %s", dst)
			if !strings.EqualFold(get("", "EnableModInVic3", "yes"), "no") {
				if paradoxLauncherRunning() {
					logf("Note: the Paradox launcher is open. Close it and convert again to switch the mod on automatically, or enable \"%s\" in a playset yourself.", display)
				} else if note, err := vic3launcher.EnableMod(filepath.Dir(filepath.Dir(dst)), dst, modDir, display, display); err != nil {
					logf("Could not switch the mod on in Victoria 3: %v", err)
				} else {
					logf("%s", note)
					enabled = true
				}
			}
		}
	}
	if enabled {
		logf("Done. Start Victoria 3 (the playset \"%s\" is active) and begin a new game.", display)
	} else {
		logf("Done. Enable the mod \"%s\" in the Victoria 3 launcher (Playsets) and start a new game.", display)
	}
	exit(0)
}

func sanitize(s string) string {
	re := regexp.MustCompile(`[^A-Za-z0-9_]+`)
	s = strings.Trim(re.ReplaceAllString(s, "_"), "_")
	if len(s) > 60 {
		s = s[:60]
	}
	if s == "" {
		s = "EU5_Converted"
	}
	return s
}

var locLine = regexp.MustCompile(`^\s*([A-Za-z0-9_\.\-]+):\d*\s*"(.*)"\s*(#.*)?$`)
var locRefs = regexp.MustCompile(`\$[^$]*\$|\[[^\]]*\]|#[a-zA-Z_]+ |#!|@[a-z_]+!`)

// loadEU5Names reads EU5 English localisation for country names. Mods (for
// example the output of a CK3 to EU5 converter) override the base game.
func loadEU5Names(eu5Dir string, modDirs []string, logf func(string, ...any)) map[string]string {
	names := map[string]string{}
	roots := []string{}
	for _, m := range modDirs {
		roots = append(roots, m)
	}
	roots = append(roots, filepath.Join(eu5Dir, "game"))
	for _, base := range roots {
		for _, sub := range []string{"main_menu", "in_game"} {
			root := filepath.Join(base, sub, "localization", "english")
			filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() || !strings.HasSuffix(p, "_l_english.yml") {
					return nil
				}
				b, err := os.ReadFile(p)
				if err != nil {
					return nil
				}
				for _, line := range strings.Split(string(b), "\n") {
					m := locLine.FindStringSubmatch(line)
					if m == nil {
						continue
					}
					v := strings.TrimSpace(locRefs.ReplaceAllString(m[2], ""))
					if v != "" {
						if _, ok := names[m[1]]; !ok {
							names[m[1]] = v
						}
					}
				}
				return nil
			})
		}
	}
	logf("Read %d EU5 localisation strings for names.", len(names))
	return names
}

func installMod(src, modDir, modsRoot string) (string, error) {
	if modsRoot == "" {
		// created when missing: Victoria 3 makes this folder on its first start,
		// and picks up mods that are already there
		modsRoot = filepath.Join(documentsDir(), "Paradox Interactive", "Victoria 3", "mod")
	}
	os.MkdirAll(modsRoot, 0o755)
	dst := filepath.Join(modsRoot, modDir)
	var err error
	os.RemoveAll(dst)
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(t, b, 0o644)
	})
	return dst, err
}

// documentsDir returns the user's Documents folder (also when redirected).
func documentsDir() string { return winpaths.DocumentsDir() }

var versionRe = regexp.MustCompile(`(?i)^version\s*(\d+)$`)

// findEU5Mods decides which EU5 mod folders belong to the save.
// setting: "" = automatic, "none" = no mods, otherwise folders separated by ';'.
// Automatic: if the save contains CK3-converted religions (ck3_*), use the
// versionN folder with the highest number in the EU5 mod folder, because the
// CK3 to EU5 converter is updated often.
func findEU5Mods(setting string, s *eu5.Save, logf func(string, ...any)) []string {
	setting = strings.TrimSpace(setting)
	if strings.EqualFold(setting, "none") {
		return nil
	}
	if setting != "" {
		var out []string
		for _, p := range strings.Split(setting, ";") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		logf("Using EU5 mod folder(s) from configuration: %s", strings.Join(out, "; "))
		checkMod(out, s, logf)
		return out
	}
	// The mods EU5 itself had enabled: the active playset in playsets.json.
	if mods := activePlaysetMods(logf); len(mods) > 0 {
		logf("Using the mods from your active EU5 playset: %s (set EU5ModDirectory to choose others, or \"none\").", strings.Join(mods, "; "))
		checkMod(mods, s, logf)
		return mods
	}
	ck3 := false
	for _, r := range s.Religions {
		if strings.HasPrefix(r.Name, "ck3_") {
			ck3 = true
			break
		}
	}
	if !ck3 {
		return nil
	}
	modRoot := filepath.Join(documentsDir(), "Paradox Interactive", "Europa Universalis V", "mod")
	ents, err := os.ReadDir(modRoot)
	if err != nil {
		logf("This save was converted from CK3, but the EU5 mod folder %s could not be read; CK3 names will be missing.", modRoot)
		return nil
	}
	best, bestN := "", -1
	for _, e := range ents {
		if m := versionRe.FindStringSubmatch(e.Name()); e.IsDir() && m != nil {
			var n int
			fmt.Sscan(m[1], &n)
			if n > bestN {
				best, bestN = filepath.Join(modRoot, e.Name()), n
			}
		}
	}
	if best == "" {
		logf("This save was converted from CK3, but no versionN mod folder was found in %s.", modRoot)
		return nil
	}
	logf("Save was converted from CK3; using the newest CK3 to EU5 mod: %s (set EU5ModDirectory to choose another).", best)
	checkMod([]string{best}, s, logf)
	return []string{best}
}

// checkMod warns when the save uses CK3 religions that the chosen mod does not define.
func checkMod(dirs []string, s *eu5.Save, logf func(string, ...any)) {
	defined := map[string]bool{}
	for _, d := range dirs {
		filepath.WalkDir(filepath.Join(d, "in_game", "common", "religions"), func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			b, _ := os.ReadFile(p)
			for _, m := range regexp.MustCompile(`(?m)^(\w+)\s*=\s*\{`).FindAllStringSubmatch(string(b), -1) {
				defined[m[1]] = true
			}
			return nil
		})
	}
	var missing []string
	for _, r := range s.Religions {
		if strings.HasPrefix(r.Name, "ck3_") && !defined[r.Name] {
			missing = append(missing, r.Name)
		}
	}
	if len(missing) > 0 {
		logf("WARNING: the save uses %d CK3 religions that this mod does not define (%s...). The save was probably made with another version of the CK3 to EU5 converter; set EU5ModDirectory to the matching version.", len(missing), missing[0])
	}
}

// activePlaysetMods returns the enabled mod folders of the active playset in
// Documents\Paradox Interactive\Europa Universalis V\playsets.json.
func activePlaysetMods(logf func(string, ...any)) []string {
	path := filepath.Join(documentsDir(), "Paradox Interactive", "Europa Universalis V", "playsets.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Playsets []struct {
			Name     string `json:"name"`
			IsActive bool   `json:"isActive"`
			Mods     []struct {
				Path      string `json:"path"`
				IsEnabled bool   `json:"isEnabled"`
			} `json:"orderedListMods"`
		} `json:"playsets"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &doc); err != nil {
		logf("Note: could not read %s: %v", path, err)
		return nil
	}
	var out []string
	for _, ps := range doc.Playsets {
		if !ps.IsActive {
			continue
		}
		for _, m := range ps.Mods {
			dir := filepath.Clean(filepath.FromSlash(strings.TrimRight(m.Path, "/\\")))
			if m.IsEnabled && dir != "." {
				if st, err := os.Stat(dir); err == nil && st.IsDir() {
					out = append(out, dir)
				}
			}
		}
	}
	return out
}
