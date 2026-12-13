// Package winpaths finds the games and the user's Documents folder on Windows.
package winpaths

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Steam folder names of the games.
const (
	Vic3Folder = "Victoria 3"
	EU5Folder  = "Europa Universalis V"
)

// DocumentsDir returns the user's Documents folder, also when Windows has moved
// it (OneDrive, another drive).
func DocumentsDir() string {
	var cands []string
	if d := expandPercent(regString(hkcu, `Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`, "Personal")); d != "" {
		cands = append(cands, d)
	}
	if d := regString(hkcu, `Software\Microsoft\Windows\CurrentVersion\Explorer\Shell Folders`, "Personal"); d != "" {
		cands = append(cands, d)
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		cands = append(cands, filepath.Join(home, "Documents"), filepath.Join(home, "OneDrive", "Documents"))
	}
	for _, d := range cands {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	if len(cands) > 0 {
		return cands[len(cands)-1]
	}
	return "."
}

// ParadoxDir is Documents\Paradox Interactive\<game>.
func ParadoxDir(game string) string {
	return filepath.Join(DocumentsDir(), "Paradox Interactive", game)
}

var percentRe = regexp.MustCompile(`%([A-Za-z0-9_]+)%`)

func expandPercent(s string) string {
	return percentRe.ReplaceAllStringFunc(s, func(m string) string { return os.Getenv(strings.Trim(m, "%")) })
}

// ValidGame tells whether dir is a game install (it has a game folder).
func ValidGame(dir string) bool {
	if dir == "" {
		return false
	}
	st, err := os.Stat(filepath.Join(dir, "game"))
	return err == nil && st.IsDir()
}

var libPathRe = regexp.MustCompile(`"path"\s+"([^"]+)"`)

// SteamLibraries lists every Steam library folder (steamapps\common inside them).
func SteamLibraries() []string {
	var roots []string
	if d := regString(hkcu, `Software\Valve\Steam`, "SteamPath"); d != "" {
		roots = append(roots, filepath.FromSlash(d))
	}
	if d := regString(hklm, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"); d != "" {
		roots = append(roots, d)
	}
	roots = append(roots, `C:\Program Files (x86)\Steam`, `C:\Program Files\Steam`)
	seen := map[string]bool{}
	var libs []string
	add := func(p string) {
		p = filepath.Clean(p)
		k := strings.ToLower(p)
		if !seen[k] {
			seen[k] = true
			libs = append(libs, filepath.Join(p, "steamapps", "common"))
		}
	}
	for _, r := range roots {
		add(r)
		if b, err := os.ReadFile(filepath.Join(r, "steamapps", "libraryfolders.vdf")); err == nil {
			for _, m := range libPathRe.FindAllStringSubmatch(string(b), -1) {
				add(strings.ReplaceAll(m[1], `\\`, `\`))
			}
		}
	}
	// common library places on other drives
	for _, drive := range "CDEFGHIJ" {
		for _, sub := range []string{`SteamLibrary`, `Steam`, `Games\Steam`, `Program Files (x86)\Steam`} {
			p := string(drive) + `:\` + sub
			if st, err := os.Stat(filepath.Join(p, "steamapps")); err == nil && st.IsDir() {
				add(p)
			}
		}
	}
	return libs
}

// FindGame looks for the game in every Steam library.
func FindGame(folder string) string {
	for _, lib := range SteamLibraries() {
		if d := filepath.Join(lib, folder); ValidGame(d) {
			return d
		}
	}
	return ""
}
