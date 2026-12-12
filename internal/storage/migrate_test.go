package storage

import (
	"path/filepath"
	"testing"
)

func TestMigrateFreshDatabase(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var n int
	if err := db.Writer.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n < 3 {
		t.Fatalf("expected migrations recorded, got %d", n)
	}
	if err := db.Writer.QueryRow(`SELECT COUNT(*) FROM seen_news`).Scan(&n); err != nil {
		t.Fatal(err)
	}
}
