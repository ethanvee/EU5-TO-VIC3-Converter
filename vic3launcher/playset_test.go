package vic3launcher

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// A launcher database with the tables and columns EnableMod uses (as in the Paradox launcher).
func makeDB(t *testing.T, dir string) {
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(filepath.Join(dir, "launcher-v2.sqlite")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE playsets (id char(36) PRIMARY KEY, name varchar(255), isActive boolean, loadOrder varchar(255), pdxId INT, pdxUserId char(36), createdOn datetime NOT NULL, updatedOn datetime, syncedOn datetime, lastServerChecksum varchar(255), isRemoved boolean DEFAULT false, hasNotApprovedChanges boolean DEFAULT '0', syncState varchar(255), state varchar(255) DEFAULT 'private', owned boolean DEFAULT '1', author varchar(255) DEFAULT '', subscribersCount int DEFAULT '0', ratingsCount int DEFAULT '0', description varchar(255) DEFAULT '', offDisk boolean DEFAULT '0', version varchar(255))`,
		`CREATE TABLE mods (id char(36) PRIMARY KEY, pdxId varchar(255), steamId varchar(255), gameRegistryId text, name varchar(255), displayName varchar(255), version varchar(255), dirPath text, status varchar(255) NOT NULL, source varchar(255) NOT NULL)`,
		`CREATE TABLE playsets_mods (playsetId char(36), modId char(36), enabled boolean DEFAULT '1', position integer, PRIMARY KEY (playsetId, modId))`,
		`INSERT INTO playsets (id, name, isActive, createdOn) VALUES ('old', 'Vanilla', 1, '1')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
}

func TestEnableMod(t *testing.T) {
	dir := t.TempDir()
	makeDB(t, dir)
	for i := 0; i < 2; i++ { // second run updates the same playset
		note, err := EnableMod(dir, `C:\x\mod\Test`, "Test", "EU5 Converted: Test", "EU5 Converted: Test")
		if err != nil {
			t.Fatal(err)
		}
		t.Log(note)
	}
	db, _ := sql.Open("sqlite3", "file:"+filepath.ToSlash(filepath.Join(dir, "launcher-v2.sqlite")))
	defer db.Close()
	var active string
	db.QueryRow(`SELECT name FROM playsets WHERE isActive = 1`).Scan(&active)
	var nPlaysets, nMods, nLinks int
	db.QueryRow(`SELECT count(*) FROM playsets`).Scan(&nPlaysets)
	db.QueryRow(`SELECT count(*) FROM mods`).Scan(&nMods)
	db.QueryRow(`SELECT count(*) FROM playsets_mods`).Scan(&nLinks)
	if active != "EU5 Converted: Test" || nPlaysets != 2 || nMods != 1 || nLinks != 1 {
		t.Fatalf("active=%q playsets=%d mods=%d links=%d", active, nPlaysets, nMods, nLinks)
	}
	if _, err := os.Stat(filepath.Join(dir, "launcher-v2.sqlite.before-eu5tovic3")); err != nil {
		t.Fatal("no backup")
	}
	if _, err := EnableMod(t.TempDir(), "x", "x", "x", "x"); err == nil {
		t.Fatal("missing database should be an error")
	}
}
