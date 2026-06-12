package localimport

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScanValidAuthReturnsSafeSummary(t *testing.T) {
	source := t.TempDir()
	writeAuth(t, source, validAuth("secret-access"), 0o600)

	summary, err := (Scanner{Source: source}).Scan()
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if summary.Source != source || !summary.TokensPresent || !summary.AccountIDPresent {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.Mode != "0600" || !summary.Private {
		t.Fatalf("mode/private = %s/%v, want 0600 true", summary.Mode, summary.Private)
	}
	if summary.Recommendation != "importable" {
		t.Fatalf("recommendation = %q", summary.Recommendation)
	}
	if strings.Contains(summary.String(), "secret-access") {
		t.Fatalf("summary leaked token: %s", summary.String())
	}
}

func TestScanWarnsWhenSourceAuthIsNotPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mode bits are platform-specific")
	}
	source := t.TempDir()
	writeAuth(t, source, validAuth("secret-access"), 0o644)

	summary, err := (Scanner{Source: source}).Scan()
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if summary.Private || !strings.Contains(summary.Recommendation, "not private") {
		t.Fatalf("summary = %+v, want privacy warning", summary)
	}
}

func TestScanRejectsMissingMalformedAndIncompleteAuth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.T, string)
		want  string
	}{
		{"missing", func(*testing.T, string) {}, "auth.json"},
		{"malformed", func(t *testing.T, source string) { writeAuth(t, source, `{`, 0o600) }, "parse"},
		{"incomplete", func(t *testing.T, source string) { writeAuth(t, source, `{"tokens":{"access_token":"a"}}`, 0o600) }, "required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := t.TempDir()
			tc.setup(t, source)
			_, err := (Scanner{Source: source}).Scan()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Scan() error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestScanRefusesSymlinkSourceAndAuth(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink behavior varies on Windows")
	}
	target := t.TempDir()
	sourceLink := filepath.Join(t.TempDir(), "source-link")
	if err := os.Symlink(target, sourceLink); err != nil {
		t.Fatal(err)
	}
	if _, err := (Scanner{Source: sourceLink}).Scan(); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("Scan() symlink source error = %v", err)
	}

	source := t.TempDir()
	authTarget := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(authTarget, []byte(validAuth("secret-access")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(authTarget, filepath.Join(source, "auth.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := (Scanner{Source: source}).Scan(); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("Scan() symlink auth error = %v", err)
	}
}

func TestImportCreatesManagedAccountWithPrivateAuth(t *testing.T) {
	source := t.TempDir()
	writeAuth(t, source, validAuth("secret-access"), 0o600)
	root := t.TempDir()

	imported, err := (Scanner{Source: source}).Import(root, "default")
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if imported.Name != "default" || !imported.Authenticated {
		t.Fatalf("imported = %+v", imported)
	}
	authPath := filepath.Join(imported.Home, "auth.json")
	data, err := os.ReadFile(authPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "secret-access") {
		t.Fatalf("target auth missing copied token")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(authPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("target auth mode = %04o, want 0600", info.Mode().Perm())
		}
	}
}

func TestImportRefusesExistingTarget(t *testing.T) {
	source := t.TempDir()
	writeAuth(t, source, validAuth("secret-access"), 0o600)
	root := t.TempDir()
	if _, err := (Scanner{Source: source}).Import(root, "default"); err != nil {
		t.Fatal(err)
	}
	if _, err := (Scanner{Source: source}).Import(root, "default"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("Import() error = %v, want existing target error", err)
	}
}

func writeAuth(t *testing.T, source, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(source, "auth.json"), []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func validAuth(access string) string {
	return `{
  "OPENAI_API_KEY": null,
  "tokens": {
    "id_token": "id-secret",
    "access_token": "` + access + `",
    "refresh_token": "refresh-secret",
    "account_id": "account-id"
  },
  "last_refresh": "2026-06-02T00:00:00Z"
}`
}
