//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const createNoWindow = 0x08000000

// hideWindow keeps console programs (the converter, PowerShell) out of sight.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func browserPaths() []string {
	var out []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if b := os.Getenv(env); b != "" {
			out = append(out, filepath.Join(b, `Microsoft\Edge\Application\msedge.exe`), filepath.Join(b, `Google\Chrome\Application\chrome.exe`))
		}
	}
	return out
}

// openWindow shows the page in an Edge (or Chrome) app window. Every launch
// gets its own browser profile, so the window is always a separate browser
// process: closing it ends the launcher, and it is never handed to (or slowed
// down by) another browser window. Falls back to the default browser.
func openWindow(url string) *os.Process {
	base := filepath.Join(os.Getenv("LOCALAPPDATA"), "EU5toVic3Launcher")
	cleanOldProfiles(base)
	profile := filepath.Join(base, fmt.Sprintf("browser-%d", os.Getpid()))
	os.MkdirAll(profile, 0o755)
	for _, b := range browserPaths() {
		if _, err := os.Stat(b); err != nil {
			continue
		}
		cmd := exec.Command(b, "--app="+url, "--user-data-dir="+profile, "--window-size=1120,940",
			"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync",
			"--disable-background-timer-throttling", "--disable-renderer-backgrounding", "--disable-backgrounding-occluded-windows")
		if err := cmd.Start(); err == nil {
			llog("Opened the window with %s (process %d).", b, cmd.Process.Pid)
			return cmd.Process
		} else {
			llog("Could not start %s: %v", b, err)
		}
	}
	llog("No Edge or Chrome found; opening the default browser.")
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	return nil
}

// cleanOldProfiles deletes browser profiles of earlier launches that are no
// longer in use (a running browser keeps its "lockfile" open, so it cannot be removed).
func cleanOldProfiles(base string) {
	dirs, _ := filepath.Glob(filepath.Join(base, "browser*"))
	for _, d := range dirs {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			continue
		}
		lock := filepath.Join(d, "lockfile")
		if _, err := os.Stat(lock); err == nil {
			if os.Remove(lock) != nil {
				continue // in use by an open launcher window
			}
		}
		os.RemoveAll(d)
	}
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// browse shows a Windows file or folder dialog and returns the chosen path ("" if cancelled).
func browse(kind, start, title string) (string, error) {
	var script string
	owner := `$f = New-Object System.Windows.Forms.Form -Property @{TopMost=$true; ShowInTaskbar=$false; WindowState='Minimized'}; $f.Show(); $f.Hide();`
	if kind == "file" || kind == "ck3file" {
		dir := start
		filter := "EU5 save game (.eu5)|*.eu5|All files|*.*"
		if kind == "ck3file" {
			filter = "CK3 save game (.ck3)|*.ck3|All files|*.*"
		}
		if st, err := os.Stat(start); err == nil && !st.IsDir() {
			dir = filepath.Dir(start)
		}
		script = `Add-Type -AssemblyName System.Windows.Forms; ` + owner +
			`$d = New-Object System.Windows.Forms.OpenFileDialog; $d.Title = ` + psQuote(title) +
			`; $d.Filter = ` + psQuote(filter) + `; $d.InitialDirectory = ` + psQuote(dir) +
			`; if ($d.ShowDialog($f) -eq 'OK') { [Console]::Out.Write($d.FileName) }`
	} else {
		script = `Add-Type -AssemblyName System.Windows.Forms; ` + owner +
			`$d = New-Object System.Windows.Forms.FolderBrowserDialog; $d.Description = ` + psQuote(title) +
			`; $d.UseDescriptionForTitle = $true; $d.SelectedPath = ` + psQuote(start) +
			`; if ($d.ShowDialog($f) -eq 'OK') { [Console]::Out.Write($d.SelectedPath) }`
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-ExecutionPolicy", "Bypass", "-Command",
		"[Console]::OutputEncoding = [Text.Encoding]::UTF8; "+script)
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("could not open the Windows dialog: " + err.Error())
	}
	return strings.TrimSpace(string(out)), nil
}

// openPath opens a file or folder in Explorer or its default program.
func openPath(p string) error {
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		return exec.Command("explorer.exe", p).Start()
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", p).Start()
}

// showError shows a Windows message box (the launcher has no console).
func showError(msg string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	t, _ := syscall.UTF16PtrFromString(msg)
	c, _ := syscall.UTF16PtrFromString("EU5 to Victoria 3 Converter")
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
