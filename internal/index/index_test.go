package index

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stoicknight/stoa/internal/domain"
	"github.com/stoicknight/stoa/internal/frontmatter"
	"github.com/stoicknight/stoa/internal/store"
	"github.com/stoicknight/stoa/internal/store/dbx"
)

const (
	idOne = "00000000-0000-7777-8000-000000000001"
	idTwo = "00000000-0000-7777-8000-000000000002"
)

// newVault makes a temp vault with a migrated DB plus the given files.
func newVault(t *testing.T, files map[string]string) (*store.Store, string) {
	t.Helper()
	vault := t.TempDir()
	for _, d := range []string{domain.FolderNote, domain.FolderJournal, domain.FolderDoc, ".stoa"} {
		if err := os.MkdirAll(filepath.Join(vault, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for rel, content := range files {
		abs := filepath.Join(vault, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(context.Background(), filepath.Join(vault, ".stoa", "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, vault
}

// noteContent renders frontmatter + body with a fixed id for determinism.
func noteContent(id, title, typ string, tags []string, body string) string {
	m := frontmatter.Meta{ID: id, Title: title, Type: typ, Tags: tags, Created: "2026-01-01T00:00:00Z", Updated: "2026-01-01T00:00:00Z"}
	out, err := frontmatter.Render(m, body)
	if err != nil {
		panic(err)
	}
	return out
}

func idByTitle(t *testing.T, st *store.Store, title string) string {
	t.Helper()
	rows, err := st.Q.ListAllNotes(context.Background(), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if strings.EqualFold(r.Title, title) {
			return r.ID
		}
	}
	t.Fatalf("no note titled %s", title)
	return ""
}

var tagParams = dbx.ListNotesByTagParams{Tag: "pk", Limit: 100}

func TestReindexRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, vault := newVault(t, map[string]string{
		"notes/zettel.md": noteContent(idOne, "Zettel", "note", []string{"pk"}, "links to [[Doc One]] and [[Missing]]\n"),
		"docs/one.md":     noteContent(idTwo, "Doc One", "doc", nil, "back to [[Zettel]]\n"),
	})

	res, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatalf("first reindex: %v", err)
	}
	if res.Files != 2 || res.Updated != 2 || res.Links != 3 {
		t.Fatalf("first reindex result = %+v, want {2 2 0 3}", res)
	}
	oneID := idByTitle(t, st, "Doc One")
	back, err := st.Q.GetBacklinks(ctx, &oneID)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 || back[0].Title != "Zettel" {
		t.Fatalf("backlinks = %+v, want Zettel", back)
	}
	// tags were indexed
	rows, err := st.Q.ListNotesByTag(ctx, tagParams)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Title != "Zettel" {
		t.Fatalf("list by tag = %+v", rows)
	}

	// second reindex: unchanged hashes must skip writes.
	res2, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Updated != 0 || res2.Pruned != 0 || res2.Links != 3 {
		t.Fatalf("second reindex result = %+v", res2)
	}

	// third reindex after removing a file: orphan pruning.
	if err := os.Remove(filepath.Join(vault, "notes", "zettel.md")); err != nil {
		t.Fatal(err)
	}
	res3, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatal(err)
	}
	if res3.Pruned != 1 {
		t.Fatalf("pruned = %d, want 1", res3.Pruned)
	}
	linksLeft, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatal(err)
	}
	if linksLeft.Links != 1 {
		t.Fatalf("links after prune = %d, want 1 (unresolved kept)", linksLeft.Links)
	}
	if _, err := st.Q.GetNoteByID(ctx, idOne); err == nil {
		t.Fatal("pruned note still present")
	}
}

// TestReindexPruneCascades pins the foreign_keys contract: pruning a
// deleted note's row must take its tag and link rows with it, both when
// the note is the link source and when it is the link target.
func TestReindexPruneCascades(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, vault := newVault(t, map[string]string{
		"notes/first.md":  noteContent(idOne, "First", "note", []string{"pk"}, "see [[Second]]\n"),
		"notes/second.md": noteContent(idTwo, "Second", "note", nil, "back to [[First]]\n"),
	})
	if _, err := Reindex(ctx, st, vault); err != nil {
		t.Fatalf("first reindex: %v", err)
	}
	countRows := func(t *testing.T, query string, args ...any) int {
		t.Helper()
		var n int
		if err := st.DB.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := countRows(t, `SELECT COUNT(*) FROM tags`); got != 1 {
		t.Fatalf("tags before prune = %d, want 1", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM links`); got != 2 {
		t.Fatalf("links before prune = %d, want 2", got)
	}

	if err := os.Remove(filepath.Join(vault, "notes", "first.md")); err != nil {
		t.Fatal(err)
	}
	res, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatalf("reindex after removal: %v", err)
	}
	if res.Pruned != 1 {
		t.Fatalf("pruned = %d, want 1", res.Pruned)
	}
	// note row and its children must be gone (ON DELETE CASCADE)
	if got := countRows(t, `SELECT COUNT(*) FROM tags`); got != 0 {
		t.Fatalf("tag rows left after prune = %d, want 0", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM links WHERE source_id = ?`, idOne); got != 0 {
		t.Fatalf("links sourced by pruned note = %d, want 0", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM links WHERE target_id = ?`, idOne); got != 0 {
		t.Fatalf("links targeting pruned note = %d, want 0", got)
	}
	// the surviving note's re-resolved link stays, now unresolved
	if got := countRows(t, `SELECT COUNT(*) FROM links`); got != 1 {
		t.Fatalf("links after prune = %d, want 1 (unresolved kept)", got)
	}
	if _, err := st.Q.GetNoteByID(ctx, idTwo); err != nil {
		t.Fatalf("surviving note lost: %v", err)
	}
}

// TestForeignKeysEnforced proves the pragma is live on every pooled
// connection: child rows without a parent must be rejected.
func TestForeignKeysEnforced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, _ := newVault(t, nil)
	if err := st.Q.InsertTag(ctx, dbx.InsertTagParams{NoteID: "ghost", Tag: "pk"}); err == nil {
		t.Fatal("tag with unknown note_id: expected foreign-key violation")
	}
	if err := st.Q.InsertLink(ctx, dbx.InsertLinkParams{SourceID: "ghost", Target: "x", Kind: "ref"}); err == nil {
		t.Fatal("link with unknown source_id: expected foreign-key violation")
	}
	var on int
	if err := st.DB.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&on); err != nil {
		t.Fatal(err)
	}
	if on != 1 {
		t.Fatalf("PRAGMA foreign_keys = %d, want 1", on)
	}
}

func TestReindexAutoID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := "notes/raw.md"
	st, vault := newVault(t, map[string]string{
		path: "---\ntitle: Raw\ntype: note\ntags: \ncreated: c\nupdated: u\n---\nbody\n",
	})
	res, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatalf("reindex: %v", err)
	}
	if res.Files != 1 || res.Updated != 1 {
		t.Fatalf("result = %+v", res)
	}
	raw, err := os.ReadFile(filepath.Join(vault, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	meta, _, ok := frontmatter.Parse(string(raw))
	if !ok || len(meta.ID) != 36 {
		t.Fatalf("auto id not injected: %q", meta.ID)
	}
}

func TestReindexRejectsBadType(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, vault := newVault(t, map[string]string{
		"notes/bad.md": "---\nid: x1\ntitle: Bad\ntype: tweet\n---\n",
	})
	if _, err := Reindex(ctx, st, vault); err == nil {
		t.Fatal("expected error for unknown type")
	}
}

// TestReindexCVAndLetter pins the end-to-end option for todo #4: cv and
// letter notes index like notes — no walk failure, visible in list/search.
func TestReindexCVAndLetter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, vault := newVault(t, map[string]string{
		"gen/my-cv.md":     noteContent(idOne, "My CV", "cv", nil, "## Experience\nAcme."),
		"gen/cover.md":     noteContent(idTwo, "Cover Letter", "letter", nil, "Dear team,"),
		"notes/regular.md": noteContent("00000000-0000-7777-8000-000000000003", "Regular", "note", nil, "hello"),
	})
	res, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatalf("reindex with cv/letter notes: %v", err)
	}
	if res.Updated != 3 {
		t.Errorf("updated = %d, want 3", res.Updated)
	}
	rows, err := st.Q.ListAllNotes(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]string{}
	for _, r := range rows {
		types[r.Title] = r.Type
	}
	if types["My CV"] != "cv" || types["Cover Letter"] != "letter" || types["Regular"] != "note" {
		t.Errorf("indexed types = %v", types)
	}
	// searchable through the ordinary FTS path
	ids, err := st.Q.SearchNoteIDs(ctx, dbx.SearchNoteIDsParams{Pattern: "%experience%", Max: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 {
		t.Errorf("search 'experience' returned %d ids, want 1 (the cv)", len(ids))
	}
}

func TestReindexHiddenDirsSkipped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, vault := newVault(t, map[string]string{
		"notes/keep.md":  noteContent(idOne, "Keep", "note", nil, "x"),
		".trash/gone.md": noteContent(idTwo, "Gone", "note", nil, "x"),
		".stoa/stuff.md": noteContent("00000000-0000-7777-8000-000000000009", "Stuff", "note", nil, "x"),
	})
	res, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 1 {
		t.Fatalf("hidden dirs not skipped: %+v", res)
	}
}

// noteRows counts rows in the notes table.
func noteRows(t *testing.T, st *store.Store) int {
	t.Helper()
	var n int
	if err := st.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM notes`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestReindexRejectsDuplicateIDs pins the pre-write gate: two files sharing
// one id must abort the reindex with an error naming the id and every path
// that claims it, leaving the index untouched. The id-less file in the last
// case gets a fresh UUID during collect and must not join the conflict.
func TestReindexRejectsDuplicateIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const rawNoID = "---\ntitle: Raw\ntype: note\ntags: \ncreated: c\nupdated: u\n---\nbody\n"
	tests := []struct {
		name     string
		files    map[string]string
		wantID   string
		wantPath []string
	}{
		{
			name: "within one folder",
			files: map[string]string{
				"notes/a.md": noteContent(idOne, "A", "note", nil, "a"),
				"notes/b.md": noteContent(idOne, "B", "note", nil, "b"),
			},
			wantID:   idOne,
			wantPath: []string{"notes/a.md", "notes/b.md"},
		},
		{
			name: "across folders",
			files: map[string]string{
				"notes/a.md": noteContent(idOne, "A", "note", nil, "a"),
				"docs/b.md":  noteContent(idOne, "B", "doc", nil, "b"),
			},
			wantID:   idOne,
			wantPath: []string{"notes/a.md", "docs/b.md"},
		},
		{
			name: "auto-assigned id never joins the conflict",
			files: map[string]string{
				"notes/a.md":   noteContent(idOne, "A", "note", nil, "a"),
				"notes/b.md":   noteContent(idOne, "B", "note", nil, "b"),
				"notes/raw.md": rawNoID,
			},
			wantID:   idOne,
			wantPath: []string{"notes/a.md", "notes/b.md"},
		},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st, vault := newVault(t, tt.files)
			_, err := Reindex(ctx, st, vault)
			if err == nil {
				t.Fatal("expected duplicate-id error, got nil")
			}
			for _, want := range append([]string{tt.wantID}, tt.wantPath...) {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q missing %q", err, want)
				}
			}
			if !strings.Contains(err.Error(), "reindex") {
				t.Fatalf("error %q lacks an actionable hint", err)
			}
			if got := noteRows(t, st); got != 0 {
				t.Fatalf("notes rows = %d, want 0 (error must precede any write)", got)
			}
		})
	}
}

// TestReindexDuplicateIDAgainstPopulatedIndex proves the gate protects an
// existing index: the row written before the duplicate appeared must keep
// its original path and tags.
func TestReindexDuplicateIDAgainstPopulatedIndex(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, vault := newVault(t, map[string]string{
		"notes/first.md": noteContent(idOne, "First", "note", []string{"pk"}, "x"),
	})
	if _, err := Reindex(ctx, st, vault); err != nil {
		t.Fatalf("first reindex: %v", err)
	}
	// a later copy claims the same id
	if err := os.WriteFile(filepath.Join(vault, "notes", "second.md"), []byte(noteContent(idOne, "Second", "note", nil, "y")), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Reindex(ctx, st, vault)
	if err == nil {
		t.Fatal("expected duplicate-id error, got nil")
	}
	for _, want := range []string{idOne, "notes/first.md", "notes/second.md"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q missing %q", err, want)
		}
	}
	row, err := st.Q.GetNoteByID(ctx, idOne)
	if err != nil {
		t.Fatalf("existing row lost: %v", err)
	}
	if row.Path != "notes/first.md" {
		t.Fatalf("row path = %s, want notes/first.md (index must stay unmodified)", row.Path)
	}
	rows, err := st.Q.ListNotesByTag(ctx, tagParams)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Path != "notes/first.md" {
		t.Fatalf("tags after failed reindex = %+v", rows)
	}
	if got := noteRows(t, st); got != 1 {
		t.Fatalf("notes rows = %d, want 1", got)
	}
}

// TestReindexIDChangedInFrontmatter pins AC-005: editing a note's id in
// frontmatter must re-index it under the new id, retiring the stale row
// together with its tags, links and FTS entries — instead of failing on
// the notes.path UNIQUE constraint.
func TestReindexIDChangedInFrontmatter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, vault := newVault(t, map[string]string{
		"notes/a.md": noteContent(idOne, "A", "note", []string{"pk"}, "see [[B]]\n"),
		"notes/b.md": noteContent(idTwo, "B", "note", nil, ""),
	})
	if _, err := Reindex(ctx, st, vault); err != nil {
		t.Fatalf("first reindex: %v", err)
	}
	// the user edits the id line (content changes, so the hash differs)
	newID := "00000000-0000-7777-8000-000000000003"
	if err := os.WriteFile(filepath.Join(vault, "notes", "a.md"), []byte(noteContent(newID, "A", "note", []string{"pk"}, "see [[B]]\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatalf("reindex after id change: %v", err)
	}
	if res.Updated != 1 || res.Pruned != 0 {
		t.Fatalf("result = %+v, want 1 updated, 0 pruned", res)
	}
	row, err := st.Q.GetNoteByID(ctx, newID)
	if err != nil {
		t.Fatalf("row under the new id missing: %v", err)
	}
	if row.Path != "notes/a.md" {
		t.Fatalf("new row path = %s, want notes/a.md", row.Path)
	}
	if _, err := st.Q.GetNoteByID(ctx, idOne); err == nil {
		t.Fatal("stale row with the old id still present")
	}
	countRows := func(t *testing.T, query string, args ...any) int {
		t.Helper()
		var n int
		if err := st.DB.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// the stale row's children went with it (FTS cleared, cascade for
	// tags and links); the re-resolved link lives under the new id
	if got := countRows(t, `SELECT COUNT(*) FROM tags WHERE note_id = ?`, idOne); got != 0 {
		t.Fatalf("tag rows left on the stale id = %d, want 0", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM links WHERE source_id = ?`, idOne); got != 0 {
		t.Fatalf("link rows left on the stale id = %d, want 0", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM notes_fts WHERE note_id = ?`, idOne); got != 0 {
		t.Fatalf("fts rows left on the stale id = %d, want 0", got)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM notes_fts WHERE note_id = ?`, newID); got != 1 {
		t.Fatalf("fts rows under the new id = %d, want 1", got)
	}
}

// TestReindexAllowsSameTitleAndBasename pins the non-goal: identical titles
// and identical basenames with different ids are normal vault content.
func TestReindexAllowsSameTitleAndBasename(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, vault := newVault(t, map[string]string{
		"notes/dup.md": noteContent(idOne, "Same Title", "note", nil, "a"),
		"docs/dup.md":  noteContent(idTwo, "Same Title", "doc", nil, "b"),
	})
	res, err := Reindex(ctx, st, vault)
	if err != nil {
		t.Fatalf("reindex: %v", err)
	}
	if res.Files != 2 || res.Updated != 2 {
		t.Fatalf("result = %+v, want 2 files, 2 updated", res)
	}
	if got := noteRows(t, st); got != 2 {
		t.Fatalf("notes rows = %d, want 2", got)
	}
}
