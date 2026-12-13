//go:build windows

package main

import (
	"os/exec"
	"strings"
	"syscall"
)

// paradoxLauncherRunning: the launcher keeps its database open and may overwrite our playset.
func paradoxLauncherRunning() bool {
	cmd := exec.Command("tasklist", "/FO", "CSV", "/NH")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	s := strings.ToLower(string(out))
	return strings.Contains(s, "\"paradox launcher.exe\"") || strings.Contains(s, "\"dowser.exe\"")
}
