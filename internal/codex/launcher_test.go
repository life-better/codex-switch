package codex

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoginSetsHomeAndForcesFileCredentialStore(t *testing.T) {
	launcher, output := stubLauncher(t)
	home := filepath.Join(t.TempDir(), "account", "home")

	if err := launcher.Login(context.Background(), home, []string{"--device-auth"}); err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	env, args := readInvocation(t, output)
	if env != home {
		t.Fatalf("CODEX_HOME = %q, want %q", env, home)
	}
	want := []string{"login", "-c", `cli_auth_credentials_store="file"`, "--device-auth"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestRunPreservesArgumentsAfterMandatoryConfig(t *testing.T) {
	launcher, output := stubLauncher(t)

	if err := launcher.Run(context.Background(), "/private/home", []string{"exec", "review this"}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	_, args := readInvocation(t, output)
	want := []string{"-c", `cli_auth_credentials_store="file"`, "exec", "review this"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestAppUsesAccountHomeAndWorkspace(t *testing.T) {
	launcher, output := stubLauncher(t)

	if err := launcher.App(context.Background(), "/private/home", "/private/project"); err != nil {
		t.Fatalf("App() error = %v", err)
	}

	env, args := readInvocation(t, output)
	if env != "/private/home" {
		t.Fatalf("CODEX_HOME = %q, want %q", env, "/private/home")
	}
	want := []string{"-c", `cli_auth_credentials_store="file"`, "app", "/private/project"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestVersionCapturesCodexOutput(t *testing.T) {
	launcher, _ := stubLauncher(t)

	version, err := launcher.Version(context.Background())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}
	if version != "codex-stub 1.0" {
		t.Fatalf("Version() = %q, want stub version", version)
	}
}

func TestVersionIgnoresSuccessfulStderrNoise(t *testing.T) {
	launcher, _ := stubLauncher(t)
	t.Setenv("CODEX_STUB_WARN", "1")

	version, err := launcher.Version(context.Background())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}
	if version != "codex-stub 1.0" {
		t.Fatalf("Version() = %q, want stdout only", version)
	}
}

func TestLoginStatusSetsHomeAndForcesFileCredentialStore(t *testing.T) {
	launcher, output := stubLauncher(t)

	status, err := launcher.LoginStatus(context.Background(), "/private/home")
	if err != nil {
		t.Fatalf("LoginStatus() error = %v", err)
	}
	if status != "logged in" {
		t.Fatalf("LoginStatus() = %q, want logged in", status)
	}

	env, args := readInvocation(t, output)
	if env != "/private/home" {
		t.Fatalf("CODEX_HOME = %q, want %q", env, "/private/home")
	}
	want := []string{"login", "status", "-c", `cli_auth_credentials_store="file"`}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestRunRejectsCredentialStoreOverride(t *testing.T) {
	launcher, _ := stubLauncher(t)

	err := launcher.Run(context.Background(), "/private/home", []string{"-c", `cli_auth_credentials_store="keyring"`})
	if err == nil || !strings.Contains(err.Error(), "cli_auth_credentials_store") {
		t.Fatalf("Run() error = %v, want conflicting configuration error", err)
	}
}

func TestRunRejectsCredentialStoreOverrideWithEqualsForm(t *testing.T) {
	launcher, _ := stubLauncher(t)

	for _, arg := range []string{`--config=cli_auth_credentials_store="keyring"`, `-c=cli_auth_credentials_store="keyring"`} {
		err := launcher.Run(context.Background(), "/private/home", []string{arg})
		if err == nil || !strings.Contains(err.Error(), "cli_auth_credentials_store") {
			t.Fatalf("Run(%q) error = %v, want conflicting configuration error", arg, err)
		}
	}
}

func TestRunAllowsPromptMentioningCredentialStore(t *testing.T) {
	launcher, output := stubLauncher(t)

	err := launcher.Run(context.Background(), "/private/home", []string{"exec", "explain cli_auth_credentials_store"})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	_, args := readInvocation(t, output)
	if !reflect.DeepEqual(args, []string{"-c", `cli_auth_credentials_store="file"`, "exec", "explain cli_auth_credentials_store"}) {
		t.Fatalf("args = %#v", args)
	}
}

func stubLauncher(t *testing.T) (Launcher, string) {
	t.Helper()
	output := filepath.Join(t.TempDir(), "invocation.txt")
	script := filepath.Join(t.TempDir(), "codex-stub")
	content := `#!/bin/sh
if [ "$1" = "--version" ]; then
  if [ -n "$CODEX_STUB_WARN" ]; then
    printf 'warning on stderr\n' >&2
  fi
  printf 'codex-stub 1.0\n'
  exit 0
fi
printf '%s\n' "$CODEX_HOME" > "$CAPTURE"
printf '%s\n' "$@" >> "$CAPTURE"
if [ "$1" = "login" ] && [ "$2" = "status" ]; then
  printf 'logged in\n'
fi
`
	if err := os.WriteFile(script, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAPTURE", output)
	return Launcher{Binary: script}, output
}

func readInvocation(t *testing.T, path string) (string, []string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	return lines[0], lines[1:]
}
