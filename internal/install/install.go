package install

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

type Options struct {
	Source    string
	TargetDir string
	Home      string
	PathEnv   string
	Force     bool
}

type Result struct {
	TargetPath string
	AliasPath  string
	InPath     bool
	PathAdvice string
}

func Run(opts Options) (Result, error) {
	source, err := sourcePath(opts.Source)
	if err != nil {
		return Result{}, err
	}
	targetDir, err := targetDir(opts)
	if err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("create install directory: %w", err)
	}
	target := filepath.Join(targetDir, "codex-switch")
	alias := filepath.Join(targetDir, "cs")
	for _, path := range []string{target, alias} {
		if err := checkTarget(path, opts.Force); err != nil {
			return Result{}, err
		}
	}
	for _, path := range []string{target, alias} {
		if err := copyExecutable(source, path); err != nil {
			return Result{}, err
		}
	}
	result := Result{TargetPath: target, AliasPath: alias, InPath: dirInPath(targetDir, opts.PathEnv)}
	if !result.InPath {
		result.PathAdvice = fmt.Sprintf("export PATH=%q", targetDir+string(os.PathListSeparator)+"$PATH")
	}
	return result, nil
}

func sourcePath(source string) (string, error) {
	if source != "" {
		return source, nil
	}
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve current executable: %w", err)
	}
	return path, nil
}

func targetDir(opts Options) (string, error) {
	if opts.TargetDir != "" {
		return filepath.Clean(opts.TargetDir), nil
	}
	home := opts.Home
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
	}
	return filepath.Join(home, ".local", "bin"), nil
}

func checkTarget(target string, force bool) error {
	info, err := os.Stat(target)
	if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("install target exists and is not a regular file: %s", target)
		}
		if !force {
			return fmt.Errorf("install target already exists: %s; rerun with --force to overwrite", target)
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("inspect install target: %w", err)
	}
	return nil
}

func copyExecutable(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open source executable: %w", err)
	}
	defer input.Close()

	tmp, err := os.CreateTemp(filepath.Dir(target), ".codex-switch-*")
	if err != nil {
		return fmt.Errorf("create temporary install file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := io.Copy(tmp, input); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("copy executable: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0o755); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("set executable permissions: %w", err)
		}
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync install file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close install file: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("replace install target: %w", err)
	}
	cleanup = false
	return nil
}

func dirInPath(dir, pathEnv string) bool {
	clean := filepath.Clean(dir)
	for _, entry := range filepath.SplitList(pathEnv) {
		if entry == "" {
			continue
		}
		if filepath.Clean(entry) == clean {
			return true
		}
	}
	return false
}
