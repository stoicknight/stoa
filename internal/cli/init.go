package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/stoicknight/stoa/internal/domain"
	"github.com/stoicknight/stoa/internal/store"
)

// runInit creates or adopts a vault at an explicit path (default pwd) and
// points the config at it. No implicit vault location exists anymore.
func runInit(args []string) error {
	fs := fsBase("init")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return failf("usage: stoa init [path]")
	}
	target, err := initTarget(fs.Arg(0))
	if err != nil {
		return err
	}
	configPath := fs.Lookup("config").Value.String()
	if configPath == "" {
		configPath = defaultConfigPath()
	}

	fi, err := os.Stat(target)
	if err == nil && !fi.IsDir() {
		return failf("path exists and is not a directory: %s", target)
	}
	if vaultInitialized(target) {
		fmt.Printf("already initialized: %s\n", target)
		return nil
	}

	// MkdirAll on existing dirs is a no-op, so the same loop creates the
	// full layout on fresh paths and only missing dirs on adoption.
	for _, dir := range []string{
		domain.FolderNote,
		domain.FolderJournal,
		domain.FolderDoc,
		domain.FolderGen,
		".trash",
		".stoa",
	} {
		if err := os.MkdirAll(filepath.Join(target, dir), 0o700); err != nil {
			return failf("create %s: %v", dir, err)
		}
	}
	st, err := store.Open(context.Background(), filepath.Join(target, ".stoa", "index.db"))
	if err != nil {
		return err
	}
	_ = st.Close()
	fmt.Printf("vault ready: %s (config: %s)\n", target, configPath)
	return ensureVaultConfig(configPath, target)
}

// initTarget resolves init's target: the argument if given, else pwd.
// pwd == $HOME is refused — a vault must never silently land in $HOME.
func initTarget(arg string) (string, error) {
	target := "."
	if arg != "" {
		target = arg
	}
	abs, err := filepath.Abs(expandHome(target))
	if err != nil {
		return "", failf("resolve vault: %v", err)
	}
	if arg == "" {
		if home, err := os.UserHomeDir(); err == nil {
			if absHome, err := filepath.Abs(home); err == nil && abs == absHome {
				return "", failf("refusing to create a vault in $HOME — pass a path")
			}
		}
	}
	return abs, nil
}

// vaultInitialized reports whether the path already holds a stoa vault.
func vaultInitialized(vault string) bool {
	_, err := os.Stat(filepath.Join(vault, ".stoa", "index.db"))
	return err == nil
}

// ensureVaultConfig points the config file at the vault — the interim rule
// until the multi-vault registry lands (todo #28): write the vault key
// only when the config has none, never overwrite an existing one.
func ensureVaultConfig(path, vault string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		// no config file: drop the template with the vault pre-filled
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return failf("create config dir: %v", err)
		}
		toml := fmt.Sprintf("# stoa configuration\nvault = %s   # where .md files live\neditor = \"nvim\"           # falls back to $EDITOR, then vi\ndebug = false\n", strconv.Quote(vault))
		if err := os.WriteFile(path, []byte(toml), 0o600); err != nil {
			return failf("write config: %v", err)
		}
		return nil
	}
	current := readRawConfigKey(path, "vault")
	if current != "" {
		fmt.Printf("config already points to %s (multi-vault registry pending)\n", current)
		return nil
	}
	return setConfigKey(path, "vault", vault)
}

// readRawConfigKey reads one top-level key from a config file without
// touching defaults or STOA_VAULT (init must never follow the runtime
// override).
func readRawConfigKey(path, key string) string {
	cfg := loadConfigFile(path)
	switch key {
	case "vault":
		return cfg.Vault
	case "editor":
		return cfg.Editor
	}
	return ""
}
