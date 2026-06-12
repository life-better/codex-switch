package transfer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sclihuiming/codex-switch/internal/account"
)

const fixtureSessionID = "019e1111-1111-7111-8111-111111111111"

func TestExportWritesReadableConversationWithoutDeveloperContent(t *testing.T) {
	root := t.TempDir()
	workdir := filepath.Join(root, "project")
	if err := os.MkdirAll(workdir, 0o700); err != nil {
		t.Fatal(err)
	}
	store := account.Store{Root: root}
	work, err := store.Create("work")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(filepath.Join("testdata", "session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	fixture = []byte(strings.ReplaceAll(string(fixture), "WORKDIR", workdir))
	sessionPath := filepath.Join(work.Home, "sessions", "2026", "05", "26", "rollout-"+fixtureSessionID+".jsonl")
	writeFile(t, sessionPath, fixture)

	manager := Manager{Root: root, Now: func() time.Time { return time.Date(2026, 5, 26, 10, 0, 0, 0, time.UTC) }}
	artifact, err := manager.Export("work", fixtureSessionID)
	if err != nil {
		t.Fatalf("Export() error = %v", err)
	}

	data, err := os.ReadFile(artifact.ContextPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"Source account: work", "Implement account switching.", "I will inspect the credentials design."} {
		if !strings.Contains(text, want) {
			t.Errorf("context missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "private developer setup") {
		t.Fatal("context included developer instructions")
	}
	if artifact.CWD != workdir {
		t.Fatalf("artifact.CWD = %q, want %q", artifact.CWD, workdir)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(artifact.ContextPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("context permissions = %o, want 600", info.Mode().Perm())
		}
	}
}

func TestExportLocalWritesReadableConversationFromDefaultHome(t *testing.T) {
	root := t.TempDir()
	localHome := filepath.Join(root, "local-codex")
	workdir := filepath.Join(root, "project")
	if err := os.MkdirAll(workdir, 0o700); err != nil {
		t.Fatal(err)
	}
	session := `{"type":"session_meta","payload":{"cwd":"` + filepath.ToSlash(workdir) + `"}}` + "\n" +
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Move this context."}]}}` + "\n"
	writeFile(t, filepath.Join(localHome, "sessions", "rollout-"+fixtureSessionID+".jsonl"), []byte(session))

	manager := Manager{Root: root, Now: func() time.Time { return time.Date(2026, 6, 9, 10, 0, 0, 0, time.UTC) }}
	artifact, err := manager.ExportLocal(localHome, fixtureSessionID)
	if err != nil {
		t.Fatalf("ExportLocal() error = %v", err)
	}

	if artifact.ID != "local-"+fixtureSessionID || artifact.SourceAccount != "local" {
		t.Fatalf("artifact = %+v", artifact)
	}
	data, err := os.ReadFile(artifact.ContextPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"Source account: local", "Source session: " + fixtureSessionID, "Move this context.", workdir} {
		if !strings.Contains(text, want) {
			t.Fatalf("context missing %q:\n%s", want, text)
		}
	}
}

func TestExportLocalAllowsLargeSessionFiles(t *testing.T) {
	root := t.TempDir()
	localHome := filepath.Join(root, "local-codex")
	sessionPath := filepath.Join(localHome, "sessions", "rollout-"+fixtureSessionID+".jsonl")
	if err := os.MkdirAll(filepath.Dir(sessionPath), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(sessionPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	event := []byte(`{"type":"event_msg","payload":{"type":"task_started"}}` + "\n")
	for written := int64(0); written <= 33<<20; written += int64(len(event)) {
		if _, err := file.Write(event); err != nil {
			file.Close()
			t.Fatal(err)
		}
	}
	if _, err := file.Write([]byte(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Large session should export."}]}}` + "\n")); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	artifact, err := (Manager{Root: root}).ExportLocal(localHome, fixtureSessionID)
	if err != nil {
		t.Fatalf("ExportLocal() error = %v", err)
	}
	data, err := os.ReadFile(artifact.ContextPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Large session should export.") {
		t.Fatalf("context did not include large-session message:\n%s", data)
	}
}

func TestExportFailsWhenSessionHasNoReadableMessages(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, err := store.Create("work")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(work.Home, "sessions", "rollout-"+fixtureSessionID+".jsonl")
	writeFile(t, path, []byte(`{"type":"event_msg","payload":{"type":"task_started"}}`+"\n"))

	_, err = (Manager{Root: root}).Export("work", fixtureSessionID)
	if err == nil || !strings.Contains(err.Error(), "readable") {
		t.Fatalf("Export() error = %v, want no readable content error", err)
	}
}

func TestExportRefusesSymlinkSessionFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions vary on Windows")
	}
	root := t.TempDir()
	store := account.Store{Root: root}
	work, err := store.Create("work")
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "outside.jsonl")
	writeFile(t, target, []byte(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"secret"}]}}`+"\n"))
	link := filepath.Join(work.Home, "sessions", "rollout-"+fixtureSessionID+".jsonl")
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	_, err = (Manager{Root: root}).Export("work", fixtureSessionID)
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("Export() error = %v, want symlink refusal", err)
	}
}

func TestPlanImportUsesExistingSourceDirectoryAndNewSessionPrompt(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("personal"); err != nil {
		t.Fatal(err)
	}
	workdir := filepath.Join(root, "project")
	if err := os.MkdirAll(workdir, 0o700); err != nil {
		t.Fatal(err)
	}
	transferDir := filepath.Join(root, "transfers", "work-"+fixtureSessionID)
	writeFile(t, filepath.Join(transferDir, "context.md"), []byte("# Context\n"))
	writeFile(t, filepath.Join(transferDir, "transfer.toml"), []byte(
		"source_account = \"work\"\nsource_session = \""+fixtureSessionID+"\"\nsource_cwd = \""+workdir+"\"\n"))

	plan, err := (Manager{Root: root}).PlanImport("personal", "work-"+fixtureSessionID)
	if err != nil {
		t.Fatalf("PlanImport() error = %v", err)
	}
	if plan.CWD != workdir || plan.ArtifactDir != transferDir {
		t.Fatalf("PlanImport() = %+v", plan)
	}
	if !strings.Contains(plan.Prompt, plan.ContextPath) || !strings.Contains(plan.Prompt, "prior-session context") {
		t.Fatalf("prompt = %q", plan.Prompt)
	}
}

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}
