// Package domain holds the small shared vocabulary of stoa.
package domain

import (
	"fmt"
	"strings"
)

// NoteType is the kind of document in the vault.
type NoteType string

const (
	Note    NoteType = "note"
	Journal NoteType = "journal"
	Doc     NoteType = "doc"
	CV      NoteType = "cv"
	Letter  NoteType = "letter"
)

const (
	FolderNote    = "notes"
	FolderJournal = "journal"
	FolderDoc     = "docs"
	FolderGen     = "gen"
)

// Folder returns the vault subfolder for a type.
func (t NoteType) Folder() (string, error) {
	switch t {
	case Note:
		return FolderNote, nil
	case Journal:
		return FolderJournal, nil
	case Doc:
		return FolderDoc, nil
	case CV, Letter:
		// cv and letter notes share the gen/ folder (user decision,
		// 2026-11-26): they are generated or hand-placed documents.
		return FolderGen, nil
	default:
		return "", fmt.Errorf("unknown note type %q (want note, journal, doc, cv or letter)", string(t))
	}
}

// String implements fmt.Stringer.
func (t NoteType) String() string { return string(t) }

// ParseNoteType validates a user-supplied type.
func ParseNoteType(s string) (NoteType, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "note", "n":
		return Note, nil
	case "journal", "j":
		return Journal, nil
	case "doc", "d", "documentation":
		return Doc, nil
	case "cv":
		return CV, nil
	case "letter":
		return Letter, nil
	default:
		return "", fmt.Errorf("unknown note type %q (want note, journal, doc, cv or letter)", s)
	}
}
