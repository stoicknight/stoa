package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stoicknight/stoa/internal/store/dbx"
)

// TestOpenMigrations applies migrations through store.Open and asserts
// the fresh schema is usable with foreign_keys enforcement on.
func TestOpenMigrations(t *testing.T) {
	t.Parallel()
	st, err := Open(t.Context(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = st.Close() }()
	var on int
	if err := st.DB.QueryRow("PRAGMA foreign_keys").Scan(&on); err != nil {
		t.Fatal(err)
	}
	if on != 1 {
		t.Fatalf("PRAGMA foreign_keys = %d, want 1", on)
	}
	if err := st.Q.InsertTag(t.Context(), dbx.InsertTagParams{NoteID: "ghost", Tag: "pk"}); err == nil {
		t.Fatal("tag with unknown note_id: expected foreign-key violation")
	}
}

// TestOpenRejectsBadPath pins the error path for an unopenable DSN.
func TestOpenRejectsBadPath(t *testing.T) {
	t.Parallel()
	bad := filepath.Join(t.TempDir(), "nodir", "sub", "index.db")
	if err := os.MkdirAll(filepath.Dir(bad), 0o700); err != nil {
		t.Fatal(err)
	}
	// read-only leaf: sqlite cannot create the file on open
	if err := os.Chmod(filepath.Dir(bad), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(bad), 0o700) })
	if _, err := Open(t.Context(), bad); err == nil {
		t.Fatal("expected error opening db under read-only directory")
	}
}

// TestOpenRebuildsStaleBaseline pins the ADD-0003 pre-1.0 baseline move:
// an index whose recorded user_version disagrees with the current baseline
// is deleted and rebuilt on open, not migrated in place.
func TestOpenRebuildsStaleBaseline(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "index.db")
	st, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	// simulate an index built from an older baseline: migrations applied,
	// baseline marker absent (older baselines predate user_version)
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.ExecContext(t.Context(), "PRAGMA user_version = 0"); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = Open(t.Context(), path)
	if err != nil {
		t.Fatalf("reopen after baseline mismatch: %v", err)
	}
	defer func() { _ = st.Close() }()
	var uv int
	if err := st.DB.QueryRow("PRAGMA user_version").Scan(&uv); err != nil {
		t.Fatal(err)
	}
	if uv != schemaVersion {
		t.Errorf("user_version = %d after rebuild, want %d", uv, schemaVersion)
	}
}
