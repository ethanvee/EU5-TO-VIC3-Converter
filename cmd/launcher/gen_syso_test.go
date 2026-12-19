package main

import (
	"os"
	"strings"
	"testing"
)

// The manifest must ask for Common-Controls 6.0.0.0 whatever the launcher's
// own version; any other version stops Windows from starting the launcher.
func TestManifestCommonControls(t *testing.T) {
	b, err := os.ReadFile("gen_syso.go")
	if err != nil {
		t.Skip(err)
	}
	if !strings.Contains(string(b), `name="Microsoft.Windows.Common-Controls" version="6.0.0.0"`) {
		t.Fatal("gen_syso.go: Common-Controls must be version 6.0.0.0")
	}
}
