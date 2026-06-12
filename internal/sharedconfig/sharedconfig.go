package sharedconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sclihuiming/codex-switch/internal/account"
	"github.com/sclihuiming/codex-switch/internal/fsutil"
)

var allowedPaths = []string{"config.toml", "rules", "skills"}

var ErrConfirmationRequired = errors.New("shared configuration replacement requires confirmation")

type Manager struct {
	Root string
}

func (m Manager) Pull(name string, force bool) error {
	source, err := (account.Store{Root: m.Root}).Require(name)
	if err != nil {
		return err
	}
	return m.withLock("shared", func() error {
		shared := filepath.Join(m.Root, "shared")
		hasContent, err := isNotEmpty(shared)
		if err != nil {
			return err
		}
		if hasContent && !force {
			return fmt.Errorf("%w; rerun with --force after review", ErrConfirmationRequired)
		}
		stage, err := os.MkdirTemp(m.Root, ".shared-tmp-")
		if err != nil {
			return fmt.Errorf("stage shared configuration: %w", err)
		}
		defer os.RemoveAll(stage)
		if err := os.Chmod(stage, 0o700); err != nil {
			return err
		}
		for _, rel := range allowedPaths {
			if err := copyIfPresent(filepath.Join(source.Home, rel), filepath.Join(stage, rel), ""); err != nil {
				return err
			}
		}
		if hasContent {
			if err := m.backupAllowed("shared", shared); err != nil {
				return err
			}
		}
		if err := os.RemoveAll(shared); err != nil {
			return fmt.Errorf("replace shared configuration: %w", err)
		}
		if err := os.Rename(stage, shared); err != nil {
			return fmt.Errorf("install shared configuration: %w", err)
		}
		return nil
	})
}

func (m Manager) Sync(name string) error {
	target, err := (account.Store{Root: m.Root}).Require(name)
	if err != nil {
		return err
	}
	return m.withLock("account-"+name, func() error {
		shared := filepath.Join(m.Root, "shared")
		for _, rel := range allowedPaths {
			src := filepath.Join(shared, rel)
			if _, err := os.Lstat(src); errors.Is(err, os.ErrNotExist) {
				continue
			} else if err != nil {
				return err
			}
			dst := filepath.Join(target.Home, rel)
			if _, err := os.Lstat(dst); err == nil {
				if err := m.backupPath(filepath.Join("accounts", name, rel), dst); err != nil {
					return err
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			replace := ""
			if rel == "config.toml" {
				replace = target.Home
			}
			if err := replacePath(src, dst, replace); err != nil {
				return err
			}
		}
		return nil
	})
}

func (m Manager) withLock(name string, fn func() error) error {
	lockDir := filepath.Join(m.Root, "locks")
	if err := fsutil.EnsurePrivateDir(lockDir); err != nil {
		return err
	}
	lockPath := filepath.Join(lockDir, name+".lock")
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("configuration operation for %s is already running; if the previous process is gone, remove %s", name, lockPath)
		}
		return fmt.Errorf("acquire lock: %w", err)
	}
	_, _ = fmt.Fprintf(file, "pid = %d\ncreated_at = %q\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339))
	file.Close()
	defer os.Remove(lockPath)
	return fn()
}

func (m Manager) backupAllowed(label, source string) error {
	for _, rel := range allowedPaths {
		if err := m.backupPath(filepath.Join(label, rel), filepath.Join(source, rel)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
	}
	return nil
}

func (m Manager) backupPath(rel, source string) error {
	if _, err := os.Lstat(source); err != nil {
		return err
	}
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	dst := filepath.Join(m.Root, "backups", stamp, rel)
	return copyPath(source, dst, "")
}

func isNotEmpty(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect shared configuration: %w", err)
	}
	return len(entries) > 0, nil
}

func copyIfPresent(src, dst, replaceHome string) error {
	if _, err := os.Lstat(src); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return copyPath(src, dst, replaceHome)
}

func replacePath(src, dst, replaceHome string) error {
	return replacePathWithRename(src, dst, replaceHome, os.Rename)
}

func replacePathWithRename(src, dst, replaceHome string, rename func(string, string) error) error {
	stage := dst + ".tmp"
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	if err := copyPath(src, stage, replaceHome); err != nil {
		return err
	}

	var backup string
	if _, err := os.Lstat(dst); err == nil {
		backup = fmt.Sprintf("%s.old-%d", dst, time.Now().UTC().UnixNano())
		if err := rename(dst, backup); err != nil {
			_ = os.RemoveAll(stage)
			return fmt.Errorf("stage previous %s: %w", dst, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		_ = os.RemoveAll(stage)
		return fmt.Errorf("inspect previous %s: %w", dst, err)
	}
	if err := rename(stage, dst); err != nil {
		if backup != "" {
			_ = rename(backup, dst)
		}
		_ = os.RemoveAll(stage)
		return fmt.Errorf("replace %s: %w", dst, err)
	}
	if backup != "" {
		if err := os.RemoveAll(backup); err != nil {
			return fmt.Errorf("remove previous backup %s: %w", backup, err)
		}
	}
	return nil
}

func copyPath(src, dst, replaceHome string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to copy symbolic link %s", src)
	}
	if !info.IsDir() {
		data, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("read %s: %w", src, err)
		}
		if replaceHome != "" {
			data = []byte(strings.ReplaceAll(string(data), "${CODEX_HOME}", replaceHome))
		}
		return fsutil.AtomicWrite(dst, data, 0o600)
	}
	if err := fsutil.EnsurePrivateDir(dst); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == src {
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to copy symbolic link %s", path)
		}
		if entry.IsDir() {
			return fsutil.EnsurePrivateDir(target)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return fsutil.AtomicWrite(target, data, 0o600)
	})
}
