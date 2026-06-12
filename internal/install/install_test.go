package install

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultTargetUsesLocalBin(t *testing.T) {
	source := writeSource(t, "binary")
	home := t.TempDir()

	result, err := Run(Options{Source: source, Home: home, PathEnv: ""})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := filepath.Join(home, ".local", "bin", "codex-switch")
	if result.TargetPath != want {
		t.Fatalf("target = %q, want %q", result.TargetPath, want)
	}
}

func TestDefaultInstallAlsoCreatesShortAlias(t *testing.T) {
	source := writeSource(t, "binary")
	home := t.TempDir()

	result, err := Run(Options{Source: source, Home: home, PathEnv: ""})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := filepath.Join(home, ".local", "bin", "cs")
	if result.AliasPath != want {
		t.Fatalf("alias = %q, want %q", result.AliasPath, want)
	}
	data, err := os.ReadFile(result.AliasPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "binary" {
		t.Fatalf("alias bytes = %q, want binary", data)
	}
}

func TestInstallCreatesDirectoryCopiesBytesAndMakesExecutable(t *testing.T) {
	source := writeSource(t, "binary")
	targetDir := filepath.Join(t.TempDir(), "bin")

	result, err := Run(Options{Source: source, TargetDir: targetDir, PathEnv: targetDir})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	data, err := os.ReadFile(result.TargetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "binary" {
		t.Fatalf("installed bytes = %q", data)
	}
	info, err := os.Stat(result.TargetPath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %04o, want 0755", info.Mode().Perm())
	}
	if !result.InPath || result.PathAdvice != "" {
		t.Fatalf("PATH result = %+v, want in PATH with no advice", result)
	}
}

func TestInstallRefusesExistingTargetWithoutForce(t *testing.T) {
	source := writeSource(t, "new")
	targetDir := t.TempDir()
	target := filepath.Join(targetDir, "codex-switch")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := Run(Options{Source: source, TargetDir: targetDir})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("Run() error = %v, want existing target error", err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old" {
		t.Fatalf("target was overwritten: %q", data)
	}
}

func TestInstallRefusesExistingAliasWithoutForce(t *testing.T) {
	source := writeSource(t, "new")
	targetDir := t.TempDir()
	alias := filepath.Join(targetDir, "cs")
	if err := os.WriteFile(alias, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := Run(Options{Source: source, TargetDir: targetDir})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("Run() error = %v, want existing alias error", err)
	}
	data, err := os.ReadFile(alias)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old" {
		t.Fatalf("alias was overwritten: %q", data)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "codex-switch")); !os.IsNotExist(err) {
		t.Fatalf("primary target should not be installed when alias blocks install: %v", err)
	}
}

func TestInstallForceOverwritesExistingTarget(t *testing.T) {
	source := writeSource(t, "new")
	targetDir := t.TempDir()
	target := filepath.Join(targetDir, "codex-switch")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := Run(Options{Source: source, TargetDir: targetDir, Force: true})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	data, err := os.ReadFile(result.TargetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("installed bytes = %q, want new", data)
	}
}

func TestInstallReportsPathAdviceWhenTargetDirMissingFromPath(t *testing.T) {
	source := writeSource(t, "binary")
	targetDir := filepath.Join(t.TempDir(), "bin")

	result, err := Run(Options{Source: source, TargetDir: targetDir, PathEnv: "/usr/bin:/bin"})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.InPath {
		t.Fatal("InPath = true, want false")
	}
	if !strings.Contains(result.PathAdvice, `export PATH="`) || !strings.Contains(result.PathAdvice, targetDir) {
		t.Fatalf("PathAdvice = %q", result.PathAdvice)
	}
}

func writeSource(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
