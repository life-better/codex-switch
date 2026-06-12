package sharedconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sclihuiming/codex-switch/internal/account"
)

func TestPullCopiesOnlyAllowlistedPaths(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, err := store.Create("work")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work.Home, "config.toml"), "home = \"${CODEX_HOME}\"\n")
	write(t, filepath.Join(work.Home, "rules", "default.rules"), "allow\n")
	write(t, filepath.Join(work.Home, "skills", "review", "SKILL.md"), "skill\n")
	write(t, filepath.Join(work.Home, "auth.json"), "secret-token\n")
	write(t, filepath.Join(work.Home, "sessions", "session.jsonl"), "private\n")

	manager := Manager{Root: root}
	if err := manager.Pull("work", true); err != nil {
		t.Fatalf("Pull() error = %v", err)
	}

	for _, rel := range []string{"config.toml", "rules/default.rules", "skills/review/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(root, "shared", rel)); err != nil {
			t.Errorf("shared %s: %v", rel, err)
		}
	}
	for _, rel := range []string{"auth.json", "sessions/session.jsonl"} {
		if _, err := os.Stat(filepath.Join(root, "shared", rel)); !os.IsNotExist(err) {
			t.Errorf("excluded path %s was copied", rel)
		}
	}
}

func TestPullRequiresForceWhenSharedContentAlreadyExists(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, err := store.Create("work")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work.Home, "config.toml"), "new")
	write(t, filepath.Join(root, "shared", "config.toml"), "old")

	err = (Manager{Root: root}).Pull("work", false)
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("Pull() error = %v, want confirmation error", err)
	}
}

func TestSyncExpandsTargetHomeAndDoesNotCopySecrets(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	target, err := store.Create("personal")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "shared", "config.toml"), "home = \"${CODEX_HOME}\"\n")
	write(t, filepath.Join(root, "shared", "rules", "default.rules"), "allow\n")
	write(t, filepath.Join(root, "shared", "auth.json"), "must-not-copy\n")
	write(t, filepath.Join(target.Home, "config.toml"), "old config\n")

	manager := Manager{Root: root}
	if err := manager.Sync("personal"); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(target.Home, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "home = \""+target.Home+"\"\n" {
		t.Fatalf("config.toml = %q", got)
	}
	if _, err := os.Stat(filepath.Join(target.Home, "rules", "default.rules")); err != nil {
		t.Fatalf("rules not synced: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target.Home, "auth.json")); !os.IsNotExist(err) {
		t.Fatal("auth.json was synced")
	}
	backups, err := filepath.Glob(filepath.Join(root, "backups", "*", "accounts", "personal", "config.toml"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backup paths = %v, error = %v", backups, err)
	}
}

func TestReplacePathRestoresExistingDestinationWhenInstallFails(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src.toml")
	dst := filepath.Join(root, "dst.toml")
	write(t, src, "new\n")
	write(t, dst, "old\n")

	calls := 0
	err := replacePathWithRename(src, dst, "", func(oldPath, newPath string) error {
		calls++
		if calls == 1 {
			return os.Rename(oldPath, newPath)
		}
		if calls == 3 {
			return os.Rename(oldPath, newPath)
		}
		return os.ErrPermission
	})
	if err == nil {
		t.Fatal("replacePathWithRename() error = nil, want install failure")
	}
	data, readErr := os.ReadFile(dst)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(data) != "old\n" {
		t.Fatalf("destination content = %q, want old content restored", data)
	}
}

func TestPullLockErrorIncludesCleanupPath(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, err := store.Create("work")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work.Home, "config.toml"), "config\n")
	lockPath := filepath.Join(root, "locks", "shared.lock")
	write(t, lockPath, "stale\n")

	err = (Manager{Root: root}).Pull("work", true)
	if err == nil || !strings.Contains(err.Error(), lockPath) || !strings.Contains(err.Error(), "remove") {
		t.Fatalf("Pull() error = %v, want lock cleanup guidance containing %s", err, lockPath)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
