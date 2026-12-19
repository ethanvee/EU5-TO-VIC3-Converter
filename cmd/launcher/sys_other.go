//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func hideWindow(cmd *exec.Cmd) {}

func runNative() error { return errors.New("no native window on this system") }

func openWindow(url string) *os.Process {
	fmt.Println("Open", url)
	return nil
}

func browse(kind, start, title string) (string, error) {
	return "", errors.New("file dialogs are only available on Windows")
}

func openPath(p string) error { return exec.Command("xdg-open", p).Start() }

func showError(msg string) { fmt.Fprintln(os.Stderr, msg) }
