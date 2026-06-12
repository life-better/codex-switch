package account

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/sclihuiming/codex-switch/internal/fsutil"
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type Account struct {
	Name          string
	Home          string
	Authenticated bool
}

type Store struct {
	Root string
}

var writeAccountMetadata = func(path, name string) error {
	return fsutil.AtomicWrite(path, []byte(fmt.Sprintf("name = %q\n", name)), 0o600)
}

func (s Store) Create(name string) (Account, error) {
	if !validName.MatchString(name) {
		return Account{}, fmt.Errorf("invalid account name %q", name)
	}
	dir := filepath.Join(s.Root, "accounts", name)
	if _, err := os.Stat(dir); err == nil {
		return Account{}, fmt.Errorf("account %q already exists", name)
	} else if !os.IsNotExist(err) {
		return Account{}, fmt.Errorf("inspect account %q: %w", name, err)
	}
	if err := fsutil.EnsurePrivateDir(filepath.Join(dir, "home")); err != nil {
		_ = os.RemoveAll(dir)
		return Account{}, err
	}
	if err := writeAccountMetadata(filepath.Join(dir, "account.toml"), name); err != nil {
		_ = os.RemoveAll(dir)
		return Account{}, err
	}
	return Account{Name: name, Home: filepath.Join(dir, "home")}, nil
}

func (s Store) Require(name string) (Account, error) {
	if !validName.MatchString(name) {
		return Account{}, fmt.Errorf("invalid account name %q", name)
	}
	home := filepath.Join(s.Root, "accounts", name, "home")
	info, err := os.Stat(home)
	if err != nil {
		if os.IsNotExist(err) {
			return Account{}, fmt.Errorf("account %q does not exist", name)
		}
		return Account{}, fmt.Errorf("inspect account %q: %w", name, err)
	}
	if !info.IsDir() {
		return Account{}, fmt.Errorf("account %q home is not a directory", name)
	}
	_, err = os.Stat(filepath.Join(home, "auth.json"))
	return Account{Name: name, Home: home, Authenticated: err == nil}, nil
}

func (s Store) Show(name string) (Account, error) {
	return s.Require(name)
}

func (s Store) Rename(oldName, newName string) (Account, error) {
	if !validName.MatchString(oldName) {
		return Account{}, fmt.Errorf("invalid account name %q", oldName)
	}
	if !validName.MatchString(newName) {
		return Account{}, fmt.Errorf("invalid account name %q", newName)
	}
	if _, err := s.Require(oldName); err != nil {
		return Account{}, err
	}
	oldDir := filepath.Join(s.Root, "accounts", oldName)
	newDir := filepath.Join(s.Root, "accounts", newName)
	if _, err := os.Stat(newDir); err == nil {
		return Account{}, fmt.Errorf("account %q already exists", newName)
	} else if !os.IsNotExist(err) {
		return Account{}, fmt.Errorf("inspect account %q: %w", newName, err)
	}
	if err := os.Rename(oldDir, newDir); err != nil {
		return Account{}, fmt.Errorf("rename account %q to %q: %w", oldName, newName, err)
	}
	if err := writeAccountMetadata(filepath.Join(newDir, "account.toml"), newName); err != nil {
		return Account{}, err
	}
	return s.Require(newName)
}

func (s Store) Remove(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid account name %q", name)
	}
	if _, err := s.Require(name); err != nil {
		return err
	}
	dir := filepath.Join(s.Root, "accounts", name)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove account %q: %w", name, err)
	}
	return nil
}

func (s Store) List() ([]Account, error) {
	dir := filepath.Join(s.Root, "accounts")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []Account{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	accounts := make([]Account, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !validName.MatchString(entry.Name()) {
			continue
		}
		account, err := s.Require(entry.Name())
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	sort.Slice(accounts, func(i, j int) bool {
		return accounts[i].Name < accounts[j].Name
	})
	return accounts, nil
}
