package main

// The platform-neutral part of the launcher: paths, settings in
// configuration.txt, folder detection, save game listing (with the details of
// binary saves read in the background), the launcher log and the conversion
// job. Both the native Windows window and the web page use it.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"eu5tovic3/eu5"
	"eu5tovic3/winpaths"
)

const version = "1.24" // V1.0; every update adds 0.01

// appTitle is the window title of the launcher.
const appTitle = "EU5 to Victoria 3 Converter V" + version

var (
	exeDir  string
	convDir string // folder with EU5ToVic3.exe and configuration.txt
	convExe string
	cfgPath string
)

// settingKeys are the configuration.txt keys the launcher edits, in file order.
var settingKeys = []string{"SaveGame", "OutputName", "EU5Directory", "Vic3Directory", "EU5SaveDirectory",
	"V3ModDirectory", "InstallMod", "EnableModInVic3", "EU5ModDirectory", "PopulationMode", "MinCountryProvinces", "MergeNativeNations", "Economy", "EconomySize", "Cultures", "CityNames", "Flags", "TrainedAI",
	"TabooSource", "CK3SaveGame", "AcceptedCultures", "UnownedLand", "RankThresholds", "GreatPowerLegacy", "CultureGoods", "IndustryWeight", "WealthBase", "Homelands", "ColonyConversion", "ArmySize", "UnclothedPortraits", "Taxation", "SocietalValues", "StartingTech", "RulingGroups", "StrongCrown", "Bureaucracy"}

// defaults are the values the launcher shows for settings that are not set.
var defaults = map[string]string{"PopulationMode": "eu5", "MinCountryProvinces": "0", "Economy": "eu5", "Cultures": "eu5",
	"CityNames": "owner", "Flags": "eu5", "TrainedAI": "off", "EconomySize": "1", "MergeNativeNations": "no",
	"TabooSource": "group", "AcceptedCultures": "all", "UnownedLand": "natives", "RankThresholds": "scaled", "GreatPowerLegacy": "8", "CultureGoods": "new", "IndustryWeight": "tier", "WealthBase": "economic", "Homelands": "eu5", "ColonyConversion": "fading", "ArmySize": "eu5", "UnclothedPortraits": "on", "Taxation": "eu5", "SocietalValues": "weighted", "StartingTech": "vanilla", "RulingGroups": "estates", "StrongCrown": "on", "Bureaucracy": "enough", "InstallMod": "yes", "EnableModInVic3": "yes"}

// setupPaths finds the converter folder next to the launcher (or in dir, when
// it is not empty), remembers it and starts the launcher log.
func setupPaths(dir string) {
	if dir != "" {
		exeDir = dir
	} else {
		exe, _ := os.Executable()
		exeDir = filepath.Dir(exe)
	}
	convDir = ""
	for _, d := range []string{filepath.Join(exeDir, "EU5toVic3"), exeDir} {
		if _, err := os.Stat(filepath.Join(d, "EU5ToVic3.exe")); err == nil {
			convDir = d
			break
		}
		if _, err := os.Stat(filepath.Join(d, "configuration.txt")); err == nil && convDir == "" {
			convDir = d
		}
	}
	if !exists(filepath.Join(convDir, "EU5ToVic3.exe")) {
		// The launcher was copied or moved away from the converter (for example
		// onto the Desktop): use the folder it last ran from, or search nearby.
		if d := findConverter(); d != "" {
			convDir = d
		}
	}
	if convDir == "" {
		convDir = filepath.Join(exeDir, "EU5toVic3")
	}
	if exists(filepath.Join(convDir, "EU5ToVic3.exe")) {
		rememberConverter(convDir)
	}
	convExe = filepath.Join(convDir, "EU5ToVic3.exe")
	cfgPath = filepath.Join(convDir, "configuration.txt")
	openLauncherLog()
	llog("EU5ToVic3Launcher V%s started from %s; converter folder %s (EU5ToVic3.exe found: %v)", version, exeDir, convDir, exists(convExe))
}

// ---------------------------------------------------------------- settings

func loadSettings() map[string]string {
	s := map[string]string{}
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		return s
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		s[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), "\"")
	}
	return s
}

var plainValue = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// storeSettings rewrites the given keys in configuration.txt, keeping comments.
func storeSettings(s map[string]string) error {
	b, _ := os.ReadFile(cfgPath)
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	done := map[string]bool{}
	format := func(k, v string) string {
		if plainValue.MatchString(v) && k != "SaveGame" && k != "OutputName" && !strings.HasSuffix(k, "Directory") {
			return k + " = " + v
		}
		return k + " = \"" + strings.ReplaceAll(v, "\"", "") + "\""
	}
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		k, _, ok := strings.Cut(t, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if v, has := s[k]; has {
			lines[i] = format(k, v)
			done[k] = true
		}
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var extra []string
	for _, k := range settingKeys {
		if v, has := s[k]; has && !done[k] {
			extra = append(extra, format(k, v))
		}
	}
	if len(extra) > 0 {
		lines = append(lines, "", "# Set by EU5ToVic3Launcher")
		lines = append(lines, extra...)
	}
	os.MkdirAll(filepath.Dir(cfgPath), 0o755)
	return os.WriteFile(cfgPath, []byte(strings.Join(lines, "\r\n")+"\r\n"), 0o644)
}

type detected struct {
	EU5       string `json:"eu5"`
	Vic3      string `json:"vic3"`
	EU5Saves  string `json:"eu5Saves"`
	V3Mods    string `json:"v3Mods"`
	EU5Mods   string `json:"eu5Mods"`
	Documents string `json:"documents"`
	CK3Saves  string `json:"ck3Saves"`
}

func detect() detected {
	eu5User := winpaths.ParadoxDir(winpaths.EU5Folder)
	return detected{
		EU5:       winpaths.FindGame(winpaths.EU5Folder),
		Vic3:      winpaths.FindGame(winpaths.Vic3Folder),
		EU5Saves:  filepath.Join(eu5User, "save games"),
		V3Mods:    filepath.Join(winpaths.ParadoxDir(winpaths.Vic3Folder), "mod"),
		EU5Mods:   filepath.Join(eu5User, "mod"),
		Documents: winpaths.DocumentsDir(),
		CK3Saves:  filepath.Join(winpaths.DocumentsDir(), "Paradox Interactive", "Crusader Kings III", "save games"),
	}
}

func exists(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// initialSettings loads configuration.txt and fills empty or invalid folders
// from the detected ones, plus the defaults of the options.
func initialSettings() (map[string]string, detected) {
	s := loadSettings()
	d := detect()
	fill := func(k, v string, ok func(string) bool) {
		if !ok(s[k]) && v != "" && ok(v) {
			s[k] = v
		}
	}
	fill("EU5Directory", d.EU5, winpaths.ValidGame)
	fill("Vic3Directory", d.Vic3, winpaths.ValidGame)
	fill("EU5SaveDirectory", d.EU5Saves, exists)
	if s["V3ModDirectory"] == "" {
		s["V3ModDirectory"] = d.V3Mods
	}
	for k, v := range defaults {
		if s[k] == "" {
			s[k] = v
		}
	}
	return s, d
}

type pathCheck struct {
	EU5          bool `json:"eu5"`
	Vic3         bool `json:"vic3"`
	V3Mods       bool `json:"v3mods"`
	V3ModsExists bool `json:"v3modsExists"`
}

func checkPaths(eu5, vic3, v3mods string) pathCheck {
	return pathCheck{
		EU5:          winpaths.ValidGame(eu5),
		Vic3:         winpaths.ValidGame(vic3),
		V3Mods:       v3mods != "" && (exists(v3mods) || exists(filepath.Dir(v3mods))),
		V3ModsExists: exists(v3mods),
	}
}

func clean(s map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range settingKeys {
		if v, ok := s[k]; ok {
			out[k] = strings.TrimSpace(strings.Map(func(r rune) rune {
				if r == '\n' || r == '\r' || r == '"' {
					return -1
				}
				return r
			}, v))
		}
	}
	return out
}

// ---------------------------------------------------------------- saves

type saveInfo struct {
	Path     string  `json:"path"`
	File     string  `json:"file"`
	Modified string  `json:"modified"`
	SizeMB   float64 `json:"sizeMB"`
	Date     string  `json:"date"`
	Name     string  `json:"name"`
	Label    string  `json:"label"`
	Version  string  `json:"version"`
	Country  string  `json:"country"`
	Kind     string  `json:"kind"`
	Pending  bool    `json:"pending"` // details are still being read in the background
	mod      time.Time
}

var (
	hdrDate    = regexp.MustCompile(`\n\s*date=(\d+\.\d+\.\d+)`)
	hdrName    = regexp.MustCompile(`\n\s*playthrough_name="([^"]*)"`)
	hdrLabel   = regexp.MustCompile(`\n\s*save_label="([^"]*)"`)
	hdrVersion = regexp.MustCompile(`\n\s*version="([^"]*)"`)
	hdrCountry = regexp.MustCompile(`\n\s*player_country_name="([^"]*)"`)
)

func readSaveInfo(p string) saveInfo {
	si := saveInfo{Path: p, File: filepath.Base(p), Kind: "?"}
	st, err := os.Stat(p)
	if err != nil {
		return si
	}
	si.mod = st.ModTime()
	si.Modified = st.ModTime().Format("2006-01-02 15:04")
	si.SizeMB = float64(st.Size()) / (1 << 20)
	f, err := os.Open(p)
	if err != nil {
		return si
	}
	defer f.Close()
	buf := make([]byte, 6000)
	n, _ := io.ReadFull(f, buf)
	h := string(buf[:n])
	get := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(h); m != nil {
			return m[1]
		}
		return ""
	}
	si.Date, si.Name, si.Label, si.Version, si.Country = get(hdrDate), get(hdrName), get(hdrLabel), get(hdrVersion), get(hdrCountry)
	switch {
	case strings.HasPrefix(h, "PK"):
		si.Kind = "compressed"
	case si.Date != "":
		si.Kind = "text"
	default:
		si.Kind = "binary"
		binaryDetails(&si, st.Size())
	}
	return si
}

// ---------------------------------------------------------------- binary save details

type cachedInfo struct {
	Key                                 string
	Date, Name, Label, Version, Country string
}

var (
	saveCacheMu sync.Mutex
	saveCache   map[string]cachedInfo
)

func saveCachePath() string {
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "EU5toVic3Launcher", "save_details.json")
}

// binaryDetails fills in date, country and playthrough of a binary save from
// the cache. Saves not read yet are queued for the background worker and marked
// pending, so the list (and Convert) never waits for rakaly.
func binaryDetails(si *saveInfo, size int64) {
	key := fmt.Sprintf("%d|%d", size, si.mod.UnixNano())
	saveCacheMu.Lock()
	if saveCache == nil {
		saveCache = map[string]cachedInfo{}
		if b, err := os.ReadFile(saveCachePath()); err == nil {
			json.Unmarshal(b, &saveCache)
		}
	}
	c, ok := saveCache[si.Path]
	saveCacheMu.Unlock()
	if !ok || c.Key != key {
		if exists(filepath.Join(convDir, "rakaly.dll")) && queueDetails(si.Path, key) {
			si.Pending = true
		}
		return
	}
	si.Date, si.Name, si.Label, si.Version, si.Country = c.Date, c.Name, c.Label, c.Version, c.Country
}

var (
	detailsMu      sync.Mutex
	detailsQueue   []string
	detailsKeys    = map[string]string{}
	detailsFailed  = map[string]string{} // path -> key that could not be read
	detailsWake    = make(chan struct{}, 1)
	detailsBusyNow string
)

// queueDetails adds a save to the background queue; false if it failed before.
func queueDetails(path, key string) bool {
	detailsMu.Lock()
	defer detailsMu.Unlock()
	if detailsFailed[path] == key {
		return false
	}
	if detailsBusyNow == path {
		return true // being read right now
	}
	if _, queued := detailsKeys[path]; !queued {
		detailsQueue = append(detailsQueue, path)
	}
	detailsKeys[path] = key
	select {
	case detailsWake <- struct{}{}:
	default:
	}
	return true
}

// detailsWorker reads queued saves one at a time, each in a child process, so
// a problem in rakaly.dll can never take the launcher (and its window) down.
// It pauses while a conversion runs.
func detailsWorker() {
	for {
		detailsMu.Lock()
		if len(detailsQueue) == 0 {
			detailsMu.Unlock()
			<-detailsWake
			continue
		}
		path := detailsQueue[0]
		detailsQueue = detailsQueue[1:]
		key := detailsKeys[path]
		delete(detailsKeys, path)
		detailsBusyNow = path
		detailsMu.Unlock()
		for job.isRunning() {
			time.Sleep(time.Second)
		}
		c, err := readDetailsChild(path)
		detailsMu.Lock()
		detailsBusyNow = ""
		if err != nil {
			detailsFailed[path] = key
			detailsMu.Unlock()
			llog("Could not read the details of %s: %v", filepath.Base(path), err)
			continue
		}
		detailsMu.Unlock()
		c.Key = key
		saveCacheMu.Lock()
		saveCache[path] = c
		if p := saveCachePath(); p != "" {
			os.MkdirAll(filepath.Dir(p), 0o755)
			if b, err := json.Marshal(saveCache); err == nil {
				os.WriteFile(p, b, 0o644)
			}
		}
		saveCacheMu.Unlock()
	}
}

func readDetailsChild(path string) (cachedInfo, error) {
	var c cachedInfo
	exe, err := os.Executable()
	if err != nil {
		return c, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-meta", path, filepath.Join(convDir, "rakaly.dll"))
	hideWindow(cmd)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return c, errors.New("timed out")
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(out, &c); err != nil {
		return c, errors.New("unexpected answer")
	}
	return c, nil
}

// metaMain runs in the child process: melt one save's metadata and print it as JSON.
func metaMain(path, dll string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		os.Exit(2)
	}
	meta, err := eu5.MeltMeta(raw, dll)
	if err != nil {
		os.Exit(3)
	}
	h := "\n" + string(meta)
	get := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(h); m != nil {
			return m[1]
		}
		return ""
	}
	c := cachedInfo{Date: get(hdrDate), Name: get(hdrName), Label: get(hdrLabel), Version: get(hdrVersion), Country: get(hdrCountry)}
	b, _ := json.Marshal(c)
	os.Stdout.Write(b)
}

// ---------------------------------------------------------------- launcher log

var (
	llogMu   sync.Mutex
	llogFile *os.File
)

// openLauncherLog starts launcher_log.txt next to the converter (the previous
// one is kept as launcher_log_previous.txt), for finding out what went wrong.
func openLauncherLog() {
	p := filepath.Join(convDir, "launcher_log.txt")
	os.Remove(filepath.Join(convDir, "launcher_log_previous.txt"))
	os.Rename(p, filepath.Join(convDir, "launcher_log_previous.txt"))
	f, err := os.Create(p)
	if err == nil {
		llogFile = f
	}
}

func llog(format string, args ...any) {
	llogMu.Lock()
	defer llogMu.Unlock()
	if llogFile == nil {
		return
	}
	fmt.Fprintf(llogFile, "[%s] %s\r\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

// listSaves returns the .eu5 files in dir, newest first, and whether dir exists.
func listSaves(dir string) ([]saveInfo, bool) {
	out := []saveInfo{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".eu5") {
			continue
		}
		out = append(out, readSaveInfo(filepath.Join(dir, e.Name())))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].mod.After(out[j].mod) })
	return out, dir != "" && exists(dir)
}

// saveSummary is a one-line description of a save for the launcher.
func saveSummary(s saveInfo) string {
	if s.Modified == "" {
		return "File not found: " + s.Path
	}
	date := s.Date
	if date == "" {
		date = "?"
		if s.Pending {
			date = "reading the details…"
		}
	}
	parts := []string{s.File + " — " + date}
	if s.Name != "" {
		parts = append(parts, "“"+s.Name+"”")
	}
	if s.Country != "" {
		parts = append(parts, s.Country)
	}
	if s.Version != "" {
		parts = append(parts, "EU5 "+s.Version)
	}
	parts = append(parts, fmt.Sprintf("%.0f MB", s.SizeMB))
	if s.Kind == "binary" {
		parts = append(parts, "binary save (needs rakaly.dll)")
	}
	return strings.Join(parts, " · ")
}

var nonName = regexp.MustCompile(`[^A-Za-z0-9_]+`)

// sanitizeName turns a mod name into a folder name, like the converter does.
func sanitizeName(s string) string {
	return strings.Trim(nonName.ReplaceAllString(s, "_"), "_")
}

// suggestModName is the mod name the launcher proposes for a save:
// EU5_<playthrough>_<year>.
func suggestModName(s saveInfo) string {
	year, _, _ := strings.Cut(s.Date, ".")
	n := ""
	if s.Name != "" && s.Name != year {
		n = s.Name + "_"
	}
	tail := year
	if tail == "" {
		file := filepath.Base(s.Path)
		if ext := filepath.Ext(file); strings.EqualFold(ext, ".eu5") {
			file = strings.TrimSuffix(file, ext)
		}
		base := []rune(file)
		if len(base) > 30 {
			base = base[:30]
		}
		tail = string(base)
	}
	return sanitizeName("EU5_" + n + tail)
}

// modNameHint explains where a mod name ends up.
func modNameHint(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Empty = based on the save file name."
	}
	return "Folder: " + sanitizeName(name) + " · shown in Victoria 3 as \"EU5 Converted: " + name + " (date)\""
}

type eu5Mod struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Num  int    `json:"num"`
}

var versionDirRe = regexp.MustCompile(`(?i)^version\s*(\d+)$`)

// listEU5Mods lists the folders in the EU5 mod folder, "versionN" ones first
// (newest first), then the others by name.
func listEU5Mods(root string) []eu5Mod {
	mods := []eu5Mod{}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if st, err := os.Stat(filepath.Join(root, e.Name())); err != nil || !st.IsDir() {
			continue
		}
		m := eu5Mod{Name: e.Name(), Path: filepath.Join(root, e.Name()), Num: -1}
		if v := versionDirRe.FindStringSubmatch(e.Name()); v != nil {
			m.Num, _ = strconv.Atoi(v[1])
		}
		mods = append(mods, m)
	}
	sort.Slice(mods, func(i, j int) bool {
		if mods[i].Num != mods[j].Num {
			return mods[i].Num > mods[j].Num
		}
		return strings.ToLower(mods[i].Name) < strings.ToLower(mods[j].Name)
	})
	return mods
}

// ---------------------------------------------------------------- conversion

type convJob struct {
	mu        sync.Mutex
	running   bool
	lines     []string
	exitCode  int
	progress  int
	cmd       *exec.Cmd
	outDir    string
	report    string
	installed string
	logFile   string
	cancelled bool
}

var job = &convJob{}

func (j *convJob) isRunning() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.running
}

// Progress markers from the converter log, in order.
var marks = []struct {
	text string
	pct  int
}{
	{"Save is a", 4}, {"Melting", 4}, {"Save date", 10}, {"cultures and", 14}, {" pops.", 24},
	{" locations.", 34}, {"living countries", 40}, {"land states", 48}, {"country definitions", 54},
	{"localisation strings", 58}, {"Mapped", 64}, {"Unowned EU5 land", 70}, {"Converted world has", 74},
	{"Created pops", 80}, {"Diplomacy:", 84}, {"Buildings:", 88}, {"Validation", 91},
	{"Wrote ", 95}, {"Mapping report", 96}, {"Installed the mod", 99}, {"Done.", 100},
}

var (
	wroteRe     = regexp.MustCompile(`Wrote \d+ files to (.+)$`)
	reportRe    = regexp.MustCompile(`Mapping report: (.+)$`)
	installedRe = regexp.MustCompile(`Installed the mod to (.+)$`)
)

func (j *convJob) add(line string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.lines = append(j.lines, line)
	for _, m := range marks {
		if strings.Contains(line, m.text) && m.pct > j.progress {
			j.progress = m.pct
		}
	}
	if m := wroteRe.FindStringSubmatch(line); m != nil {
		j.outDir = strings.TrimSpace(m[1])
	}
	if m := reportRe.FindStringSubmatch(line); m != nil {
		j.report = strings.TrimSpace(m[1])
	}
	if m := installedRe.FindStringSubmatch(line); m != nil {
		j.installed = strings.TrimSpace(m[1])
	}
}

// jobState is a snapshot of the conversion job.
type jobState struct {
	Lines     []string `json:"lines"`
	Next      int      `json:"next"`
	Running   bool     `json:"running"`
	ExitCode  int      `json:"exitCode"`
	Progress  int      `json:"progress"`
	OutDir    string   `json:"outDir"`
	Report    string   `json:"report"`
	Installed string   `json:"installed"`
	LogFile   string   `json:"logFile"`
	Cancelled bool     `json:"cancelled"`
}

// snapshot returns the job state with the log lines from index from on.
func (j *convJob) snapshot(from int) jobState {
	j.mu.Lock()
	defer j.mu.Unlock()
	if from < 0 || from > len(j.lines) {
		from = 0
	}
	return jobState{
		Lines:     append([]string{}, j.lines[from:]...),
		Next:      len(j.lines),
		Running:   j.running,
		ExitCode:  j.exitCode,
		Progress:  j.progress,
		OutDir:    j.outDir,
		Report:    j.report,
		Installed: j.installed,
		LogFile:   j.logFile,
		Cancelled: j.cancelled,
	}
}

// startConvert checks the settings, saves them to configuration.txt and starts
// EU5ToVic3.exe in the background. Its output is collected in job.
func startConvert(s map[string]string) (err error) {
	s = clean(s)
	llog("Convert pressed: save %q, output name %q", s["SaveGame"], s["OutputName"])
	defer func() {
		if err != nil {
			llog("Convert refused: %s", err)
		}
	}()
	if !exists(convExe) {
		return errors.New("EU5ToVic3.exe not found in " + convDir)
	}
	if s["SaveGame"] == "" {
		return errors.New("Choose an EU5 save game first: click one in the list under 1 · Save game.")
	}
	if !exists(s["SaveGame"]) {
		return errors.New("The save game file does not exist: " + s["SaveGame"])
	}
	if !winpaths.ValidGame(s["Vic3Directory"]) {
		return errors.New("The Victoria 3 folder is not a Victoria 3 install (it needs the \"game\" folder).")
	}
	if strings.EqualFold(s["TabooSource"], "ck3") && !exists(s["CK3SaveGame"]) {
		return errors.New("Taboos from the CK3 save need the CK3 save the EU5 game came from. Choose it under Options.")
	}
	if err := storeSettings(s); err != nil {
		return errors.New("Cannot save configuration.txt: " + err.Error())
	}
	j := job
	j.mu.Lock()
	if j.running {
		j.mu.Unlock()
		return errors.New("A conversion is already running.")
	}
	j.running, j.lines, j.exitCode, j.progress = true, nil, -1, 0
	j.outDir, j.report, j.installed, j.cancelled = "", "", "", false
	j.logFile = filepath.Join(convDir, "log.txt")
	j.mu.Unlock()

	cmd := exec.Command(convExe, "-config", cfgPath, "-nopause")
	cmd.Dir = convDir
	hideWindow(cmd)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	j.mu.Lock()
	j.cmd = cmd
	j.mu.Unlock()
	if err := cmd.Start(); err != nil {
		j.mu.Lock()
		j.running = false
		j.mu.Unlock()
		return errors.New("Cannot start the converter (EU5ToVic3.exe): " + err.Error() + ". If Windows Security blocked it, allow it there and try again.")
	}
	llog("Converter started (process %d).", cmd.Process.Pid)
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1<<20)
		for sc.Scan() {
			j.add(sc.Text())
		}
		io.Copy(io.Discard, pr) // never block the converter on an over-long line
	}()
	go func() {
		err := cmd.Wait()
		pw.Close()
		time.Sleep(200 * time.Millisecond)
		j.mu.Lock()
		j.running = false
		j.exitCode = 0
		if err != nil {
			j.exitCode = 1
			if ee, ok := err.(*exec.ExitError); ok {
				j.exitCode = ee.ExitCode()
			}
		}
		if j.exitCode == 0 {
			j.progress = 100
		}
		code := j.exitCode
		j.mu.Unlock()
		llog("Converter finished with exit code %d.", code)
	}()
	return nil
}

// cancelConvert kills a running conversion.
func cancelConvert() {
	j := job
	j.mu.Lock()
	if j.running && j.cmd != nil && j.cmd.Process != nil {
		j.cancelled = true
		j.cmd.Process.Kill()
	}
	j.mu.Unlock()
}

func fatal(msg string) {
	llog("Fatal: %s", msg)
	showError(msg)
	os.Exit(1)
}

// ---------------------------------------------------------------- finding the converter

func memoryFile() string {
	d, err := os.UserCacheDir() // %LOCALAPPDATA% on Windows
	if err != nil {
		return ""
	}
	return filepath.Join(d, "EU5toVic3Launcher", "converter_folder.txt")
}

func rememberConverter(dir string) {
	f := memoryFile()
	if f == "" {
		return
	}
	if old, err := os.ReadFile(f); err == nil && strings.TrimSpace(string(old)) == dir {
		return
	}
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, []byte(dir), 0o644)
}

// findConverter returns the folder with EU5ToVic3.exe that the launcher last
// ran from, or else the newest one in the folders around the launcher.
func findConverter() string {
	if f := memoryFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			d := strings.TrimSpace(string(b))
			if exists(filepath.Join(d, "EU5ToVic3.exe")) {
				return d
			}
		}
	}
	best, bestTime := "", time.Time{}
	root := filepath.Clean(exeDir)
	baseDepth := strings.Count(root, string(filepath.Separator))
	deadline := time.Now().Add(4 * time.Second)
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || time.Now().After(deadline) {
			return filepath.SkipDir
		}
		if d.IsDir() {
			if strings.Count(p, string(filepath.Separator))-baseDepth > 4 || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(d.Name(), "EU5ToVic3.exe") {
			if info, e := d.Info(); e == nil && info.ModTime().After(bestTime) {
				best, bestTime = filepath.Dir(p), info.ModTime()
			}
		}
		return nil
	})
	return best
}
