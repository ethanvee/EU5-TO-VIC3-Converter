// Package eu5 reads Europa Universalis V save games.
package eu5

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
)

// ReadSaveText returns the save as plain (melted) text.
// Plain text saves are used directly; zip-compressed text saves are unpacked
// with the Go standard library; binary (ironman / normal compressed) saves are
// melted with rakaly.dll when it is available.
func ReadSaveText(path, rakalyDLL string, logf func(string, ...any)) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if isPlainText(raw) {
		logf("Save is a plain text save (%d MB).", len(raw)>>20)
		return raw, nil
	}
	// zip container?
	if i := bytes.Index(raw, []byte("PK\x03\x04")); i >= 0 && i < 1<<16 {
		if txt, err := unzipAll(raw[i:]); err == nil && isPlainText(txt) {
			logf("Save is a compressed text save; unpacked %d MB.", len(txt)>>20)
			return txt, nil
		}
	}
	logf("Save is binary or compressed binary; melting it with rakaly.")
	txt, err := meltWithRakaly(raw, rakalyDLL)
	if err == errUnknownTokens {
		logf("WARNING: %v. The conversion continues, but some data may be missing.", err)
		err = nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not melt binary save: %w\n\n"+
			"How to fix: start EU5 in debug mode (Steam > EU5 > Properties > Launch options: -debug_mode),\n"+
			"load this game and save it again. Saves made in debug mode are plain text, which this converter\n"+
			"reads directly without rakaly.dll. Then convert that new save.", err)
	}
	return txt, nil
}

func isPlainText(b []byte) bool {
	// skip SAV header line
	start := 0
	if bytes.HasPrefix(b, []byte("SAV")) {
		if i := bytes.IndexByte(b, '\n'); i > 0 && i < 64 {
			start = i + 1
		}
	}
	end := min(len(b), start+4096)
	if end <= start {
		return false
	}
	bad := 0
	for _, c := range b[start:end] {
		if c < 9 || (c > 13 && c < 32) {
			bad++
		}
	}
	return bad == 0 && bytes.Contains(b[start:end], []byte("="))
}

func unzipAll(b []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	// metadata first, then everything else
	for pass := 0; pass < 2; pass++ {
		for _, f := range zr.File {
			isMeta := f.Name == "meta" || f.Name == "metadata"
			if (pass == 0) != isMeta {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			_, err = io.Copy(&out, rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
			out.WriteByte('\n')
		}
	}
	if out.Len() == 0 {
		return nil, errors.New("empty zip")
	}
	return out.Bytes(), nil
}
