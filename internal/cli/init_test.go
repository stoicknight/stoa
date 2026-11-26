package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// initConfigPath returns a --config path inside the temp dir so tests
// never touch the user's real ~/.config/stoa/stoa.toml.
func initConfigPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "stoa.toml")
}

// TestInitCreatesFullLayout covers the matrix row "missing → full create".
func TestInitCreatesFullLayout(t *testing.T) {
	t.Parallel()
	vault := filepath.Join(t.TempDir(), "vault")
	cfg := initConfigPath(t)

	if err := runInit([]string{"--config", cfg, vault}); err != nil {
		t.Fatalf("runInit: %v", err)
	}
	for _, dir := range []string{"notes", "journal", "docs", "gen", ".trash", ".stoa"} {
		if fi, err := os.Stat(filepath.Join(vault, dir)); err != nil || !fi.IsDir() {
			t.Errorf("%s not created", dir)
		}
	}
	if _, err := os.Stat(filepath.Join(vault, ".stoa", "index.db")); err != nil {
		t.Errorf("index.db not created: %v", err)
	}
	// config written with the vault pre-filled
	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatalf("config not written: %v", err)
	}
	if !strings.Contains(string(raw), `vault = "`+vault+`"`) {
		t.Errorf("config missing vault key, file:\n%s", raw)
	}
}

// TestInitAdoptsExistingDir covers the matrix row "dir → adopt".
func TestInitAdoptsExistingDir(t *testing.T) {
	t.Parallel()
	vault := t.TempDir()
	if err := os.MkdirAll(filepath.Join(vault, "custom"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := initConfigPath(t)

	if err := runInit([]string{"--config", cfg, vault}); err != nil {
		t.Fatalf("runInit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vault, "custom")); err != nil {
		t.Errorf("pre-existing dir removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vault, "notes")); err != nil {
		t.Errorf("missing dir not adopted: %v", err)
	}
}

// TestInitRejectsFile covers the matrix row "file → error".
func TestInitRejectsFile(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runInit([]string{"--config", initConfigPath(t), file}); err == nil ||
		!strings.Contains(err.Error(), "not a directory") {
		t.Errorf("runInit(file) = %v, want not-a-directory error", err)
	}
}

// TestInitNoOpOnExistingVault covers the matrix row "already a stoa vault
// → no-op, exit 0".
func TestInitNoOpOnExistingVault(t *testing.T) {
	t.Parallel()
	vault := filepath.Join(t.TempDir(), "vault")
	cfg := initConfigPath(t)
	if err := runInit([]string{"--config", cfg, vault}); err != nil {
		t.Fatalf("first runInit: %v", err)
	}
	// mark the index so a destructive second run would be visible
	db := filepath.Join(vault, ".stoa", "index.db")
	if err := os.WriteFile(db, []byte("sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := runInit([]string{"--config", cfg, vault}); err != nil {
		t.Fatalf("second runInit: %v", err)
	}
	raw, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "sentinel" {
		t.Error("second init rewrote the index")
	}
}

// TestInitRefusesHome pins AC-001: init with no argument refuses $HOME.
// Not parallel: Setenv/Chdir affect the whole process.
func TestInitRefusesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	_, err := initTarget("")
	if err == nil || !strings.Contains(err.Error(), "refusing to create a vault in $HOME") {
		t.Errorf("initTarget(pwd=$HOME) = %v, want refusal", err)
	}
	// an explicit path in $HOME is allowed — the guard is pwd-only
	got, err := initTarget(filepath.Join(home, "vault"))
	if err != nil {
		t.Errorf("initTarget(explicit) error = %v", err)
	} else if got != filepath.Join(home, "vault") {
		t.Errorf("initTarget(explicit) = %q", got)
	}
}

// TestInitIgnoresStoaVaultEnv pins AC-004: STOA_VAULT never affects what
// or where init creates. Not parallel: Setenv affects the whole process.
func TestInitIgnoresStoaVaultEnv(t *testing.T) {
	vault := filepath.Join(t.TempDir(), "vault")
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	t.Setenv("STOA_VAULT", elsewhere)

	if err := runInit([]string{"--config", initConfigPath(t), vault}); err != nil {
		t.Fatalf("runInit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vault, ".stoa", "index.db")); err != nil {
		t.Errorf("vault not created at explicit path: %v", err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, ".stoa", "index.db")); err == nil {
		t.Error("STOA_VAULT influenced init's target")
	}
}

// TestInitInterimConfigRule pins AC-006: an existing vault pointer is
// never overwritten.
func TestInitInterimConfigRule(t *testing.T) {
	t.Parallel()
	vault := filepath.Join(t.TempDir(), "vault")
	cfg := initConfigPath(t)
	const recorded = "/somewhere/else"
	if err := os.WriteFile(cfg, []byte("vault = \""+recorded+"\"\neditor = \"vi\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := runInit([]string{"--config", cfg, vault}); err != nil {
		t.Fatalf("runInit: %v", err)
	}
	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `vault = "`+recorded+`"`) {
		t.Errorf("existing vault key overwritten, file:\n%s", raw)
	}
	if strings.Contains(string(raw), `vault = "`+vault+`"`) {
		t.Errorf("config rewritten to new vault, file:\n%s", raw)
	}
}

// TestNoImplicitVaultError pins AC-005: an empty vault config yields the
// actionable error, not an implicit location.
func TestNoImplicitVaultError(t *testing.T) {
	t.Parallel()
	if Default().Vault != "" {
		t.Errorf("Default().Vault = %q, want empty (no implicit vault)", Default().Vault)
	}
	_, err := vaultOf(Config{})
	if err == nil || err.Error() != "no vault configured — run stoa init [path]" {
		t.Errorf("vaultOf(empty) = %v", err)
	}
}
