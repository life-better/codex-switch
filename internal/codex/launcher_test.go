package codex

import (
	"context"
	"net/url"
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
	launcher.AppPaths = []string{filepath.Join(t.TempDir(), "Missing.app")}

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

func TestAppPrefersInstalledChatGPTAppWithoutInvokingCodexApp(t *testing.T) {
	codexLauncher, codexOutput := stubLauncher(t)
	openBinary, openOutput := stubOpen(t)
	chatGPTApp := filepath.Join(t.TempDir(), "ChatGPT.app")
	if err := os.Mkdir(chatGPTApp, 0o755); err != nil {
		t.Fatal(err)
	}
	codexLauncher.OpenBinary = openBinary
	codexLauncher.AppPaths = []string{chatGPTApp}
	codexLauncher.Platform = "darwin"

	if err := codexLauncher.App(context.Background(), "/private/home", "/private/project"); err != nil {
		t.Fatalf("App() error = %v", err)
	}

	if _, err := os.Stat(codexOutput); !os.IsNotExist(err) {
		t.Fatalf("codex binary was invoked, want direct ChatGPT open")
	}
	_, args := readInvocation(t, openOutput)
	wantPrefix := []string{"--env", "CODEX_HOME=/private/home", "-a", chatGPTApp}
	if len(args) != len(wantPrefix)+1 || !reflect.DeepEqual(args[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("open args = %#v, want prefix %#v", args, wantPrefix)
	}
	deepLink, err := url.Parse(args[len(args)-1])
	if err != nil {
		t.Fatalf("deep link parse error = %v", err)
	}
	if deepLink.Scheme != "codex" || deepLink.Host != "threads" || deepLink.Path != "/new" || deepLink.Query().Get("path") != "/private/project" {
		t.Fatalf("deep link = %q, want codex new-thread link for workspace", args[len(args)-1])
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

func stubOpen(t *testing.T) (string, string) {
	t.Helper()
	output := filepath.Join(t.TempDir(), "open-invocation.txt")
	script := filepath.Join(t.TempDir(), "open-stub")
	content := `#!/bin/sh
printf '%s\n' "$CODEX_HOME" > "$OPEN_CAPTURE"
printf '%s\n' "$@" >> "$OPEN_CAPTURE"
`
	if err := os.WriteFile(script, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPEN_CAPTURE", output)
	return script, output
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
