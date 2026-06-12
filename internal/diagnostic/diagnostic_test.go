package diagnostic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sclihuiming/codex-switch/internal/account"
)

func TestAccountStatusMissingAuthRecommendsLogin(t *testing.T) {
	root := t.TempDir()
	if _, err := (account.Store{Root: root}).Create("work"); err != nil {
		t.Fatal(err)
	}

	report := (Checker{Root: root, Codex: fakeCodex{loginErr: errors.New("not logged in")}}).AccountStatus(context.Background(), "work")

	if report.Level != Error {
		t.Fatalf("level = %s, want error", report.Level)
	}
	if report.Auth.Exists {
		t.Fatal("auth exists unexpectedly")
	}
	if !strings.Contains(report.Recommendation, "codex-switch login work -- --device-auth") {
		t.Fatalf("recommendation = %q", report.Recommendation)
	}
}

func TestAccountStatusReadyWithPrivateAuthAndLoginStatus(t *testing.T) {
	root := t.TempDir()
	work, err := (account.Store{Root: root}).Create("work")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work.Home, "auth.json"), `{"refresh_token":"secret-token"}`, 0o600)

	report := (Checker{Root: root, Codex: fakeCodex{loginOutput: "Logged in"}}).AccountStatus(context.Background(), "work")

	if report.Level != OK {
		t.Fatalf("level = %s, want ok", report.Level)
	}
	if report.Auth.Mode != "0600" || !report.Auth.Private {
		t.Fatalf("auth = %+v, want private 0600", report.Auth)
	}
	if report.LoginStatus != "ok" {
		t.Fatalf("login status = %q", report.LoginStatus)
	}
	if report.Recommendation != "ready" {
		t.Fatalf("recommendation = %q", report.Recommendation)
	}
	if strings.Contains(report.String(), "secret-token") {
		t.Fatalf("report leaked token: %s", report.String())
	}
}

func TestAccountStatusWarnsOnInsecureAuthMode(t *testing.T) {
	root := t.TempDir()
	work, err := (account.Store{Root: root}).Create("work")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work.Home, "auth.json"), `{}`, 0o644)

	report := (Checker{Root: root, Codex: fakeCodex{loginOutput: "Logged in"}}).AccountStatus(context.Background(), "work")

	if report.Level != Warn {
		t.Fatalf("level = %s, want warn", report.Level)
	}
	if report.Auth.Mode != "0644" || report.Auth.Private {
		t.Fatalf("auth = %+v, want insecure 0644", report.Auth)
	}
	if !strings.Contains(report.Recommendation, "chmod 600") {
		t.Fatalf("recommendation = %q, want chmod advice", report.Recommendation)
	}
}

func TestAccountStatusLoginFailureIsError(t *testing.T) {
	root := t.TempDir()
	work, err := (account.Store{Root: root}).Create("work")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work.Home, "auth.json"), `{}`, 0o600)

	report := (Checker{Root: root, Codex: fakeCodex{loginErr: errors.New("expired")}}).AccountStatus(context.Background(), "work")

	if report.Level != Error {
		t.Fatalf("level = %s, want error", report.Level)
	}
	if report.LoginStatus != "failed" {
		t.Fatalf("login status = %q, want failed", report.LoginStatus)
	}
	if !strings.Contains(report.Recommendation, "codex-switch login work -- --device-auth") {
		t.Fatalf("recommendation = %q", report.Recommendation)
	}
}

func TestDoctorIncludesGlobalStateAndAccountProblems(t *testing.T) {
	root := t.TempDir()
	if _, err := (account.Store{Root: root}).Create("work"); err != nil {
		t.Fatal(err)
	}

	report := (Checker{
		Root:   root,
		Binary: "codex",
		Codex:  fakeCodex{version: "codex-cli 1.0", loginErr: errors.New("missing auth")},
		App:    fakeApp{running: true},
	}).Doctor(context.Background())

	if report.Level != Error {
		t.Fatalf("level = %s, want error", report.Level)
	}
	if report.CodexVersion != "codex-cli 1.0" || report.AccountCount != 1 || report.AppStatus != "running" {
		t.Fatalf("doctor report = %+v", report)
	}
	if !HasProblems(report) {
		t.Fatal("HasProblems() = false, want true")
	}
}

func TestHasProblemsFalseForAllOK(t *testing.T) {
	if HasProblems(DoctorReport{Level: OK}, AccountReport{Level: OK}) {
		t.Fatal("HasProblems() = true, want false")
	}
}

type fakeCodex struct {
	version     string
	versionErr  error
	loginOutput string
	loginErr    error
}

func (f fakeCodex) Version(context.Context) (string, error) {
	return f.version, f.versionErr
}

func (f fakeCodex) LoginStatus(context.Context, string) (string, error) {
	return f.loginOutput, f.loginErr
}

type fakeApp struct {
	running bool
	err     error
}

func (f fakeApp) Running(context.Context) (bool, error) {
	return f.running, f.err
}

func write(t *testing.T, path, value string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), perm); err != nil {
		t.Fatal(err)
	}
}
