package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/stoicknight/stoa/internal/store"
	"github.com/stoicknight/stoa/internal/store/dbx"
)

const maxCandidates = 10

// noteRef is a DB note row slimmed down for resolution output.
type noteRef struct {
	ID    string
	Title string
}

// resolveQuery finds one note by exact id, exact path or fuzzy title/name.
func resolveQuery(ctx context.Context, st *store.Store, q string) (string, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", failf("empty note reference")
	}
	if note, err := st.Q.GetNoteByID(ctx, q); err == nil {
		return note.ID, nil
	}
	cands := candidates(ctx, st, q)
	switch len(cands) {
	case 1:
		return cands[0].ID, nil
	case 0:
		return "", failf("no note matches %q", q)
	default:
		var b strings.Builder
		fmt.Fprintf(&b, "ambiguous reference %q, candidates:\n", q)
		more := len(cands) > maxCandidates
		if more {
			cands = cands[:maxCandidates]
		}
		for _, c := range cands {
			fmt.Fprintf(&b, "  %s  %s\n", fuzzyID(c.ID, 8), c.Title)
		}
		if more {
			fmt.Fprintf(&b, "  … more than %d notes match; refine the reference\n", maxCandidates)
		}
		return "", fmt.Errorf("%s", b.String())
	}
}

// candidates returns notes matching id-prefix, exact title, path without
// .md or basename; matching happens in SQL so the whole vault is visible
// (todo #2), not just the newest rows. On ties the note created most
// recently wins.
func candidates(ctx context.Context, st *store.Store, q string) []noteRef {
	name := strings.ToLower(strings.TrimSuffix(q, ".md"))
	rows, err := st.Q.CandidateNotes(ctx, dbx.CandidateNotesParams{
		IdPattern: q + "%",
		Title:     q,
		Name:      name,
		Base:      name,
		Max:       maxCandidates + 1,
	})
	if err != nil {
		return nil
	}
	out := make([]noteRef, 0, len(rows))
	for _, n := range rows {
		out = append(out, noteRef{ID: n.ID, Title: n.Title})
	}
	return out
}

// fuzzyID cuts a long id down for display.
func fuzzyID(id string, n int) string {
	if len(id) <= n {
		return id
	}
	return id[:n] + "…"
}

// promptContinue reads stdin for a y/N confirmation.
func promptContinue(prompt string) bool {
	fmt.Printf("%s [y/N] ", prompt)
	sc := bufio.NewScanner(os.Stdin)
	if !sc.Scan() {
		return false
	}
	v := strings.TrimSpace(strings.ToLower(sc.Text()))
	return v == "y" || v == "yes"
}
