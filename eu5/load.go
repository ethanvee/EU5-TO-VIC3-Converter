// Package eu5 reads Europa Universalis V save games.
package eu5

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// ReadSaveText returns the save as plain (melted) text.
// Plain text saves are used directly; zip-compressed text saves are unpacked
// with the Go standard library; binary (ironman / normal compressed) saves are
// melted with rakaly.dll when it is available.
func ReadSaveText(path, rakalyDLL string, logf func(string, ...any)) ([]byte, error) {
	return ReadSaveTextOf("eu5", path, rakalyDLL, logf)
}

// ReadSaveTextOf is ReadSaveText for a save of another Paradox game ("ck3").
func ReadSaveTextOf(game, path, rakalyDLL string, logf func(string, ...any)) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Compressed saves are a zip archive after the header and, from EU5 1.4
	// (and CK3), after a plain text copy of the metadata: look for the archive
	// first, or the metadata would pass for a whole plain text save.
	if off := zipOffset(raw); off >= 0 {
		if txt, err := unzipAll(raw[off:]); err == nil && isPlainText(txt) {
			logf("Save is a compressed text save; unpacked %d MB.", len(txt)>>20)
			// keep the plain text metadata in front of the archive (date, version)
			start := 0
			if bytes.HasPrefix(raw, []byte("SAV")) {
				if nl := bytes.IndexByte(raw, '\n'); nl >= 0 && nl < off {
					start = nl + 1
				}
			}
			if meta := bytes.TrimSpace(raw[start:off]); isPlainText(meta) {
				txt = joinMeta(meta, txt)
			}
			return txt, nil
		}
	} else if isPlainText(raw) {
		logf("Save is a plain text save (%d MB).", len(raw)>>20)
		return raw, nil
	}
	logf("Save is binary or compressed binary; melting it with rakaly.")
	txt, err := meltWithRakaly(raw, rakalyDLL, game)
	if game == "eu5" {
		txt = quoteCustomNames(txt)
	}
	if err == errUnknownTokens {
		logf("WARNING: %v. The conversion continues, but some data may be missing.", err)
		err = nil
	}
	if err != nil && game != "eu5" {
		return nil, fmt.Errorf("could not melt the binary %s save: %w", strings.ToUpper(game), err)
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

// zipOffset returns where the zip archive of a compressed save starts, or -1
// when the save is not compressed. The header line holds the length of the
// metadata that sits between the header and the archive
// ("SAV" + 2 digits version + 2 type + 8 hex + 8 hex metadata length + ...).
// Ported from Damiaan's EU5toVic3 converter.
func zipOffset(b []byte) int {
	pk := []byte("PK\x03\x04")
	if bytes.HasPrefix(b, []byte("SAV")) {
		if nl := bytes.IndexByte(b, '\n'); nl >= 23 && nl < 64 {
			if n, err := strconv.ParseInt(string(b[15:23]), 16, 64); err == nil {
				if off := nl + 1 + int(n); off >= 0 && off+4 <= len(b) && bytes.Equal(b[off:off+4], pk) {
					return off
				}
			}
			if bytes.HasPrefix(b[nl+1:], pk) {
				return nl + 1
			}
		}
	}
	if bytes.HasPrefix(b, pk) {
		return 0
	}
	// older layouts: archive close to the start
	if i := bytes.Index(b[:min(len(b), 1<<16)], pk); i >= 0 {
		return i
	}
	return -1
}

func unzipAll(b []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	// EU5 1.4 and CK3: the game state is one file (the metadata is in front
	// of the archive, and string_lookup only belongs to binary saves)
	for _, f := range zr.File {
		if f.Name == "gamestate" {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	var out bytes.Buffer
	// metadata first, then everything else
	for pass := 0; pass < 2; pass++ {
		for _, f := range zr.File {
			isMeta := f.Name == "meta" || f.Name == "metadata"
			if (pass == 0) != isMeta || f.Name == "string_lookup" {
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

// quoteCustomNames puts quotes around the player-made names that rakaly
// writes bare (Custom_Name=New Korea): read as a word, "Grand Republic of
// New Korea" became "New". Only the rest of the line after Custom_Name= is
// the name.
func quoteCustomNames(txt []byte) []byte {
	key := []byte("Custom_Name=")
	var out []byte
	last := 0
	for i := 0; ; {
		j := bytes.Index(txt[i:], key)
		if j < 0 {
			break
		}
		v := i + j + len(key)
		end := v
		for end < len(txt) && txt[end] != '\n' && txt[end] != '\r' && txt[end] != '}' {
			end++
		}
		for end > v && (txt[end-1] == ' ' || txt[end-1] == '\t') {
			end--
		}
		val := bytes.TrimSpace(txt[v:end])
		if len(val) > 0 && val[0] != '"' && val[0] != '{' && bytes.ContainsAny(val, " \t") {
			out = append(out, txt[last:v]...)
			out = append(out, '"')
			out = append(out, bytes.ReplaceAll(val, []byte(`"`), nil)...)
			out = append(out, '"')
			last = end
		}
		i = end
	}
	if out == nil {
		return txt
	}
	return append(out, txt[last:]...)
}
