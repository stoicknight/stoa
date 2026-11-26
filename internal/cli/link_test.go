package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stoicknight/stoa/internal/frontmatter"
	"github.com/stoicknight/stoa/internal/index"
)

// linkNoteContent builds a note file with frontmatter, including an
// unknown key stoa's Meta does not model.
func linkNoteContent(id, title string, extraKey string) string {
	head := "---\nid: " + id + "\ntitle: " + title + "\ntype: note\ncreated: 2020-01-01T00:00:00Z\nupdated: 2020-01-01T00:00:00Z\n"
	if extraKey != "" {
		head += extraKey + "\n"
	}
	return head + "---\n\n# " + title + "\n"
}

// newLinkVault writes a source, target and other note and indexes them.
func newLinkVault(t *testing.T, sourceExtraKey string) (vault, sourceID string) {
	t.Helper()
	vault = t.TempDir()
	sourceID = "dd000000-0000-7777-8000-000000000001"
	files := map[string]string{
		filepath.Join("notes", "source.md"): linkNoteContent(sourceID, "source", sourceExtraKey),
		filepath.Join("notes", "target.md"): linkNoteContent("dd000000-0000-7777-8000-000000000002", "target", ""),
		filepath.Join("notes", "other.md"):  linkNoteContent("dd000000-0000-7777-8000-000000000003", "other", ""),
	}
	for rel, content := range files {
		abs := filepath.Join(vault, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("STOA_VAULT", vault)
	ctx := t.Context()
	st, _, err := openStore(ctx, loadConfig(""))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()
	if _, err := index.Reindex(ctx, st, vault); err != nil {
		t.Fatalf("reindex: %v", err)
	}
	return vault, sourceID
}

// TestLinkPreservesUnknownFrontmatter runs stoa link on a note carrying an
// unknown key and asserts the key survives byte-for-byte while updated
// changes (todo #3 + #15).
func TestLinkPreservesUnknownFrontmatter(t *testing.T) {
	const extra = "status: draft"
	vault, _ := newLinkVault(t, extra)

	if err := runLink([]string{"source", "target"}); err != nil {
		t.Fatalf("runLink: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(vault, "notes", "source.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if !strings.Contains(content, extra) {
		t.Errorf("unknown key %q not preserved, file:\n%s", extra, content)
	}
	meta, _, hasFM := frontmatter.Parse(content)
	if !hasFM {
		t.Fatal("frontmatter lost after link")
	}
	if meta.Updated == "2020-01-01T00:00:00Z" || meta.Updated == "" {
		t.Errorf("updated not bumped: %q", meta.Updated)
	}
	if meta.Created != "2020-01-01T00:00:00Z" {
		t.Errorf("created changed: %q", meta.Created)
	}
	if !strings.Contains(content, "- [[target]]") {
		t.Errorf("wikilink missing, file:\n%s", content)
	}
}

// TestLinkAppendsToExistingSection pins the existing-section behavior: a
// new link lands inside the already-present "## Linked" section.
func TestLinkAppendsToExistingSection(t *testing.T) {
	vault, _ := newLinkVault(t, "")
	// pre-seed an existing Linked section holding a different link
	path := filepath.Join(vault, "notes", "source.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	withSection := strings.Replace(string(raw), "# source\n",
		"# source\n\n## Linked\n\n- [[other]]\n", 1)
	if err := os.WriteFile(path, []byte(withSection), 0o600); err != nil {
		t.Fatal(err)
	}
	// reindex so the DB row hash matches the edited file, then link again
	st, _, err := openStore(t.Context(), loadConfig(""))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := index.Reindex(t.Context(), st, vault); err != nil {
		t.Fatalf("reindex: %v", err)
	}
	_ = st.Close()

	if err := runLink([]string{"source", "target"}); err != nil {
		t.Fatalf("runLink: %v", err)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if !strings.Contains(content, "- [[other]]") {
		t.Errorf("pre-existing link dropped, file:\n%s", content)
	}
	if !strings.Contains(content, "- [[target]]") {
		t.Errorf("new link missing, file:\n%s", content)
	}
	if strings.Count(content, "## Linked") != 1 {
		t.Errorf("section duplicated, file:\n%s", content)
	}
}
