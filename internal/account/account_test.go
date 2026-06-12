package account

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestCreateRejectsInvalidAccountName(t *testing.T) {
	store := Store{Root: t.TempDir()}
	for _, name := range []string{"", "../work", "two names", "/tmp/x", "-bad"} {
		if _, err := store.Create(name); err == nil {
			t.Fatalf("Create(%q) returned nil error", name)
		}
	}
}

func TestCreateAndRequireAccountHome(t *testing.T) {
	store := Store{Root: filepath.Join(t.TempDir(), "switch")}

	got, err := store.Create("work")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if got.Name != "work" || got.Home != filepath.Join(store.Root, "accounts", "work", "home") {
		t.Fatalf("Create() = %+v", got)
	}
	metadata, err := os.ReadFile(filepath.Join(store.Root, "accounts", "work", "account.toml"))
	if err != nil {
		t.Fatalf("read account metadata: %v", err)
	}
	if string(metadata) != "name = \"work\"\n" {
		t.Fatalf("account metadata = %q", metadata)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(got.Home)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("home permissions = %o, want 700", info.Mode().Perm())
		}
		info, err = os.Stat(filepath.Join(store.Root, "accounts", "work", "account.toml"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("metadata permissions = %o, want 600", info.Mode().Perm())
		}
	}

	required, err := store.Require("work")
	if err != nil {
		t.Fatalf("Require() error = %v", err)
	}
	if required.Home != got.Home {
		t.Fatalf("Require().Home = %q, want %q", required.Home, got.Home)
	}
	if _, err := store.Create("work"); err == nil {
		t.Fatal("duplicate Create() returned nil error")
	}
}

func TestCreateCleansPartialAccountWhenMetadataWriteFails(t *testing.T) {
	root := t.TempDir()
	store := Store{Root: root}
	original := writeAccountMetadata
	writeAccountMetadata = func(_, _ string) error {
		return errors.New("metadata write failed")
	}
	t.Cleanup(func() {
		writeAccountMetadata = original
	})

	if _, err := store.Create("work"); err == nil {
		t.Fatal("Create() error = nil, want metadata write failure")
	}
	if _, err := os.Stat(filepath.Join(root, "accounts", "work")); !os.IsNotExist(err) {
		t.Fatalf("partial account directory still exists, stat err = %v", err)
	}
}

func TestListSortsAccountsAndOnlyReportsAuthPresence(t *testing.T) {
	store := Store{Root: t.TempDir()}
	if _, err := store.Create("personal"); err != nil {
		t.Fatal(err)
	}
	work, err := store.Create("work")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work.Home, "auth.json"), []byte("super-secret-token"), 0o600); err != nil {
		t.Fatal(err)
	}

	accounts, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	names := []string{accounts[0].Name, accounts[1].Name}
	if !reflect.DeepEqual(names, []string{"personal", "work"}) {
		t.Fatalf("names = %v", names)
	}
	if accounts[0].Authenticated || !accounts[1].Authenticated {
		t.Fatalf("authenticated flags = %#v", accounts)
	}
	if strings.Contains(strings.Join(names, " "), "super-secret-token") {
		t.Fatal("List exposed credential content")
	}
}

func TestShowReturnsExistingAccount(t *testing.T) {
	root := t.TempDir()
	store := Store{Root: root}
	created, err := store.Create("work")
	if err != nil {
		t.Fatal(err)
	}

	shown, err := store.Show("work")
	if err != nil {
		t.Fatalf("Show() error = %v", err)
	}
	if shown.Name != "work" || shown.Home != created.Home {
		t.Fatalf("Show() = %+v, want created account", shown)
	}
}

func TestRenameMovesAccountUpdatesMetadataAndPreservesHome(t *testing.T) {
	root := t.TempDir()
	store := Store{Root: root}
	created, err := store.Create("old")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(created.Home, "auth.json"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	renamed, err := store.Rename("old", "new")
	if err != nil {
		t.Fatalf("Rename() error = %v", err)
	}
	if renamed.Name != "new" || !strings.HasSuffix(renamed.Home, filepath.Join("new", "home")) {
		t.Fatalf("Rename() = %+v", renamed)
	}
	if _, err := store.Require("old"); err == nil {
		t.Fatal("old account still exists")
	}
	data, err := os.ReadFile(filepath.Join(renamed.Home, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "secret" {
		t.Fatalf("auth content = %q", data)
	}
	meta, err := os.ReadFile(filepath.Join(root, "accounts", "new", "account.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta), `name = "new"`) {
		t.Fatalf("metadata = %q", meta)
	}
}

func TestRenameRefusesInvalidMissingAndExistingTargets(t *testing.T) {
	root := t.TempDir()
	store := Store{Root: root}
	if _, err := store.Create("old"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create("taken"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		oldName string
		newName string
		want    string
	}{
		{"old", "-bad", "invalid"},
		{"missing", "new", "does not exist"},
		{"old", "taken", "already exists"},
	} {
		if _, err := store.Rename(tc.oldName, tc.newName); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Rename(%q, %q) error = %v, want %q", tc.oldName, tc.newName, err, tc.want)
		}
	}
}

func TestRemoveDeletesOnlyAccountDirectory(t *testing.T) {
	root := t.TempDir()
	store := Store{Root: root}
	if _, err := store.Create("work"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "shared"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "shared", "config.toml"), []byte("shared"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := store.Remove("work"); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if _, err := store.Require("work"); err == nil {
		t.Fatal("account still exists")
	}
	if data, err := os.ReadFile(filepath.Join(root, "shared", "config.toml")); err != nil || string(data) != "shared" {
		t.Fatalf("shared config = %q, err = %v", data, err)
	}
}

func TestRemoveRefusesMissingAccount(t *testing.T) {
	err := (Store{Root: t.TempDir()}).Remove("missing")
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("Remove() error = %v, want missing account error", err)
	}
}
