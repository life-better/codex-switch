package cockpit

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sclihuiming/codex-switch/internal/account"
)

func TestScanCurrentReturnsMaskedMetadata(t *testing.T) {
	source := t.TempDir()
	record := readFixture(t, "current-record.json")
	writeRecord(t, filepath.Join(source, "codex_accounts", "codex_source-work.json"), record)

	got, err := (Scanner{Source: source}).Scan()
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("Scan() count = %d, want 1", len(got))
	}
	recordInfo := got[0]
	if recordInfo.SourceID != "source-work" || recordInfo.MaskedEmail != "a***@example.com" || recordInfo.Source != "current" {
		t.Fatalf("Scan()[0] = %+v", recordInfo)
	}
	if recordInfo.TokenGeneration != 3 || !recordInfo.TokenUpdatedAt.Equal(time.Unix(1779782400, 0).UTC()) {
		t.Fatalf("freshness = %+v", recordInfo)
	}
}

func TestScanRejectsSymbolicLinkRecord(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions vary on Windows")
	}
	source := t.TempDir()
	target := filepath.Join(source, "outside.json")
	writeRecord(t, target, readFixture(t, "current-record.json"))
	dir := filepath.Join(source, "codex_accounts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "codex_link.json")); err != nil {
		t.Fatal(err)
	}

	_, err := (Scanner{Source: source}).Scan()
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("Scan() error = %v, want symbolic link rejection", err)
	}
}

func TestScanRejectsIncompleteRecord(t *testing.T) {
	source := t.TempDir()
	writeRecord(t, filepath.Join(source, "codex_accounts", "codex_bad.json"), []byte(`{"id":"bad","email":"b@example.com"}`))

	_, err := (Scanner{Source: source}).Scan()
	if err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("Scan() error = %v, want required fields error", err)
	}
}

func TestScanBackupKeepsNewestSnapshotPerAccount(t *testing.T) {
	source := t.TempDir()
	writeRecord(t, filepath.Join(source, "codex_accounts", "codex_live.json"),
		recordJSON("live-id", "account-work", 3, 1779782400))
	writeBackup(t, filepath.Join(source, "backups", "backup.zip"), [][]byte{
		recordJSON("backup-id", "account-work", 4, 1779782500),
		recordJSON("second-id", "account-two", 1, 1779782400),
	})

	got, err := (Scanner{Source: source, IncludeBackups: true}).Scan()
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("Scan() count = %d, want 2", len(got))
	}
	if got[0].SourceID != "backup-id" || got[0].Source != "backup.zip" || got[0].TokenGeneration != 4 {
		t.Fatalf("selected work snapshot = %+v", got[0])
	}
}

func TestScanPrefersCurrentWhenFreshnessMatchesBackup(t *testing.T) {
	source := t.TempDir()
	writeRecord(t, filepath.Join(source, "codex_accounts", "codex_live.json"),
		recordJSON("live-id", "account-work", 3, 1779782400))
	writeBackup(t, filepath.Join(source, "backups", "backup.zip"), [][]byte{
		recordJSON("backup-id", "account-work", 3, 1779782400),
	})

	got, err := (Scanner{Source: source, IncludeBackups: true}).Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SourceID != "live-id" || got[0].Source != "current" {
		t.Fatalf("Scan() = %+v", got)
	}
}

func TestImportWritesCodexAuthIntoNewPrivateAccount(t *testing.T) {
	source := t.TempDir()
	writeRecord(t, filepath.Join(source, "codex_accounts", "codex_live.json"),
		recordJSON("live-id", "account-work", 3, 1779782400))
	toolRoot := t.TempDir()

	imported, err := (Scanner{Source: source}).Import(toolRoot, "live-id", "work")
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	authPath := filepath.Join(imported.Home, "auth.json")
	data, err := os.ReadFile(authPath)
	if err != nil {
		t.Fatal(err)
	}
	var auth struct {
		APIKey      *string `json:"OPENAI_API_KEY"`
		LastRefresh string  `json:"last_refresh"`
		Tokens      struct {
			AccessToken  string `json:"access_token"`
			IDToken      string `json:"id_token"`
			RefreshToken string `json:"refresh_token"`
			AccountID    string `json:"account_id"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(data, &auth); err != nil {
		t.Fatal(err)
	}
	if auth.APIKey != nil || auth.LastRefresh != time.Unix(1779782400, 0).UTC().Format(time.RFC3339) ||
		auth.Tokens.AccessToken != "access-secret" || auth.Tokens.IDToken != "id-secret" ||
		auth.Tokens.RefreshToken != "refresh-secret" || auth.Tokens.AccountID != "account-work" {
		t.Fatalf("imported auth content mismatch: %+v", auth)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(authPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("auth permissions = %o, want 600", info.Mode().Perm())
		}
	}
}

func TestImportRefusesExistingManagedAccount(t *testing.T) {
	source := t.TempDir()
	writeRecord(t, filepath.Join(source, "codex_accounts", "codex_live.json"),
		recordJSON("live-id", "account-work", 3, 1779782400))
	toolRoot := t.TempDir()
	if _, err := (account.Store{Root: toolRoot}).Create("work"); err != nil {
		t.Fatal(err)
	}

	_, err := (Scanner{Source: source}).Import(toolRoot, "live-id", "work")
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("Import() error = %v, want existing account error", err)
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeRecord(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func recordJSON(id, accountID string, generation, updated int64) []byte {
	return []byte(fmt.Sprintf(`{
  "id": %q,
  "email": "alice@example.com",
  "account_id": %q,
  "token_generation": %d,
  "token_updated_at": %d,
  "tokens": {"access_token": "access-secret", "id_token": "id-secret", "refresh_token": "refresh-secret"}
}`, id, accountID, generation, updated))
}

func writeBackup(t *testing.T, path string, records [][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	member, err := writer.Create("accounts/codex.json")
	if err != nil {
		t.Fatal(err)
	}
	values := make([]string, 0, len(records))
	for _, record := range records {
		values = append(values, string(record))
	}
	if _, err := member.Write([]byte("[" + strings.Join(values, ",") + "]")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
