// Package vic3launcher turns a converted mod on in the Paradox launcher of
// Victoria 3, the way the ParadoxGameConverters frontend (Fronter) does it:
// a playset named after the mod, made the active one, with the mod in it.
package vic3launcher

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func uuid() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// EnableMod puts the mod (installed at modDir, folder name folder) into a playset
// called playsetName in docsDir/launcher-v2.sqlite and makes it the active playset.
// It returns a note for the log. The database is backed up first.
func EnableMod(docsDir, modDir, folder, modName, playsetName string) (string, error) {
	dbPath := filepath.Join(docsDir, "launcher-v2.sqlite")
	if _, err := os.Stat(dbPath); err != nil {
		return "", fmt.Errorf("the Victoria 3 launcher has not been opened on this PC yet (no %s); open it once, then enable the mod in a playset there", dbPath)
	}
	if err := copyFile(dbPath, dbPath+".before-eu5tovic3"); err != nil {
		return "", fmt.Errorf("could not back up the launcher database: %w", err)
	}
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return "", err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)

	if _, err := tx.Exec(`UPDATE playsets SET isActive = 0 WHERE isActive = 1`); err != nil {
		return "", fmt.Errorf("launcher database: %w", err)
	}
	var playsetID string
	err = tx.QueryRow(`SELECT id FROM playsets WHERE name = ?`, playsetName).Scan(&playsetID)
	switch {
	case err == sql.ErrNoRows:
		playsetID = uuid()
		if _, err := tx.Exec(`INSERT INTO playsets (id, name, isActive, isRemoved, hasNotApprovedChanges, createdOn) VALUES (?, ?, 1, 0, 0, ?)`,
			playsetID, playsetName, now); err != nil {
			return "", fmt.Errorf("creating the playset: %w", err)
		}
	case err != nil:
		return "", fmt.Errorf("launcher database: %w", err)
	default:
		if _, err := tx.Exec(`DELETE FROM playsets_mods WHERE playsetId = ?`, playsetID); err != nil {
			return "", err
		}
		if _, err := tx.Exec(`UPDATE playsets SET isActive = 1, updatedOn = ? WHERE id = ?`, now, playsetID); err != nil {
			return "", err
		}
	}
	// the mod: reuse the launcher's own row for this folder if it has one
	registry := "mod/" + folder + ".mod"
	var modID string
	err = tx.QueryRow(`SELECT id FROM mods WHERE dirPath = ? OR dirPath = ? OR gameRegistryId = ?`,
		modDir, strings.ReplaceAll(modDir, `\`, "/"), registry).Scan(&modID)
	if err == sql.ErrNoRows {
		modID = uuid()
		if _, err := tx.Exec(`INSERT INTO mods (id, status, source, version, gameRegistryId, name, dirPath) VALUES (?, 'ready_to_play', 'local', '1', ?, ?, ?)`,
			modID, registry, modName, modDir); err != nil {
			return "", fmt.Errorf("registering the mod: %w", err)
		}
	} else if err != nil {
		return "", err
	} else {
		tx.Exec(`UPDATE mods SET name = ?, status = 'ready_to_play' WHERE id = ?`, modName, modID)
	}
	if _, err := tx.Exec(`INSERT INTO playsets_mods (playsetId, modId, enabled, position) VALUES (?, ?, 1, 0)`, playsetID, modID); err != nil {
		return "", fmt.Errorf("adding the mod to the playset: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return fmt.Sprintf("Victoria 3: playset %q is now active with the mod switched on (launcher database backed up as launcher-v2.sqlite.before-eu5tovic3).", playsetName), nil
}
