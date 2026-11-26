package domain

import "testing"

// TestParseNoteType pins the accepted spellings per type.
func TestParseNoteType(t *testing.T) {
	tests := []struct {
		in   string
		want NoteType
	}{
		{"note", Note},
		{"n", Note},
		{"NOTE", Note},
		{" journal ", Journal},
		{"j", Journal},
		{"doc", Doc},
		{"d", Doc},
		{"documentation", Doc},
		{"cv", CV},
		{"CV", CV},
		{"letter", Letter},
		{"Letter", Letter},
	}
	for _, tt := range tests {
		got, err := ParseNoteType(tt.in)
		if err != nil {
			t.Errorf("ParseNoteType(%q) error = %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseNoteType(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	for _, bad := range []string{"", "blog", "memo"} {
		if _, err := ParseNoteType(bad); err == nil {
			t.Errorf("ParseNoteType(%q) = nil error, want unknown-type error", bad)
		}
	}
}

// TestFolder pins the vault subfolder per type; cv and letter share gen/.
func TestFolder(t *testing.T) {
	tests := []struct {
		in   NoteType
		want string
	}{
		{Note, FolderNote},
		{Journal, FolderJournal},
		{Doc, FolderDoc},
		{CV, FolderGen},
		{Letter, FolderGen},
	}
	for _, tt := range tests {
		got, err := tt.in.Folder()
		if err != nil {
			t.Errorf("Folder(%q) error = %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Folder(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	if _, err := NoteType("bogus").Folder(); err == nil {
		t.Error("Folder(bogus) = nil error, want unknown-type error")
	}
}
