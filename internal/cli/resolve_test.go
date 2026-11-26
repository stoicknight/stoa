package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stoicknight/stoa/internal/store"
	"github.com/stoicknight/stoa/internal/store/dbx"
)

// newResolveStore opens a temp index and inserts the given notes.
func newResolveStore(t *testing.T, notes []dbx.UpsertNoteParams) *store.Store {
	t.Helper()
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for _, n := range notes {
		if err := st.Q.UpsertNote(t.Context(), n); err != nil {
			t.Fatalf("upsert %s: %v", n.ID, err)
		}
	}
	return st
}

// oldestRow is the row for the note the 10-newest cap used to hide: it is
// created first but sorts last, so it fell outside ListAllNotes' limit.
func oldestRow() dbx.UpsertNoteParams {
	return dbx.UpsertNoteParams{
		ID:      "aa000000-0000-7777-8000-000000000001",
		Path:    "notes/oldest-target.md",
		Title:   "oldest target",
		Type:    "note",
		Created: "2020-01-01T00:00:00Z",
		Updated: "2020-01-01T00:00:00Z",
		Hash:    "h1",
	}
}

func fillRow(id, path, title string, created string) dbx.UpsertNoteParams {
	return dbx.UpsertNoteParams{
		ID:      id,
		Path:    path,
		Title:   title,
		Type:    "note",
		Created: created,
		Updated: created,
		Hash:    id,
	}
}

// TestResolveSeesWholeVault resolves a note beyond the 10 newest by id
// prefix, by title and by filename (todo #2).
func TestResolveSeesWholeVault(t *testing.T) {
	notes := []dbx.UpsertNoteParams{oldestRow()}
	for i := 2; i <= 15; i++ {
		num := fmt.Sprintf("%02d", i)
		notes = append(notes, fillRow(
			"bb000000-0000-7777-8000-"+fmt.Sprintf("%012d", i),
			"notes/filler-"+num+".md",
			"filler "+num,
			"2026-01-01T00:00:00Z",
		))
	}
	st := newResolveStore(t, notes)

	for _, q := range []string{"aa000000", "oldest target", "oldest-target"} {
		got, err := resolveQuery(t.Context(), st, q)
		if err != nil {
			t.Errorf("resolveQuery(%q) error = %v", q, err)
			continue
		}
		if got != oldestRow().ID {
			t.Errorf("resolveQuery(%q) = %q, want %q", q, got, oldestRow().ID)
		}
	}
}

// TestResolveAmbiguousListsExactCandidates pins the ambiguity message on a
// two-note id-prefix tie.
func TestResolveAmbiguousListsExactCandidates(t *testing.T) {
	a := fillRow("cc000000-0000-7777-8000-0000000000aa", "notes/twin-a.md", "twin alpha", "2026-01-01T00:00:00Z")
	b := fillRow("cc000000-0000-7777-8000-0000000000bb", "notes/twin-b.md", "twin beta", "2026-01-02T00:00:00Z")
	st := newResolveStore(t, []dbx.UpsertNoteParams{a, b})

	_, err := resolveQuery(t.Context(), st, "cc000000")
	if err == nil {
		t.Fatal("expected ambiguity error")
	}
	msg := err.Error()
	for _, want := range []string{`ambiguous reference "cc000000"`, "twin alpha", "twin beta", a.ID[:8], b.ID[:8]} {
		if !strings.Contains(msg, want) {
			t.Errorf("ambiguity message missing %q:\n%s", want, msg)
		}
	}
}

// TestResolveNoMatchPinsError pins the no-match error (no candidate list).
func TestResolveNoMatchPinsError(t *testing.T) {
	st := newResolveStore(t, []dbx.UpsertNoteParams{oldestRow()})

	_, err := resolveQuery(t.Context(), st, "nothing-matches-this")
	if err == nil || err.Error() != `no note matches "nothing-matches-this"` {
		t.Errorf("resolveQuery(no match) error = %v", err)
	}
}
