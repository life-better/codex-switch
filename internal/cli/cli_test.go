package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sclihuiming/codex-switch/internal/account"
	desktopapp "github.com/sclihuiming/codex-switch/internal/app"
)

func TestAccountAddAndList(t *testing.T) {
	root := t.TempDir()
	out := execute(t, root, "", "account", "add", "work")
	if !strings.Contains(out, "work") {
		t.Fatalf("account add output = %q", out)
	}
	out = execute(t, root, "", "account", "list")
	if !strings.Contains(out, "work") || !strings.Contains(out, "not logged in") {
		t.Fatalf("account list output = %q", out)
	}
}

func TestAccountStatusReportsManagedHomeAndRecommendation(t *testing.T) {
	root := t.TempDir()
	execute(t, root, "", "account", "add", "work")
	stub, _ := stubCodex(t)

	out, err := executeWithController(t, root, stub, "", &fakeAppController{}, "account", "status", "work")
	if err == nil {
		t.Fatalf("account status error = nil, output = %s, want degraded status error", out)
	}
	for _, want := range []string{"account: work", filepath.Join(root, "accounts", "work", "home"), "auth.json: missing", "recommendation: run codex-switch login work -- --device-auth"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status output missing %q:\n%s", want, out)
		}
	}
}

func TestAccountStatusAllReportsEveryAccount(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, _ := store.Create("work")
	personal, _ := store.Create("personal")
	write(t, filepath.Join(work.Home, "auth.json"), `{}`)
	write(t, filepath.Join(personal.Home, "auth.json"), `{}`)
	stub, _ := stubCodex(t)

	out := execute(t, root, stub, "account", "status", "--all")
	for _, want := range []string{"account: personal", "account: work", "login status: ok", "recommendation: ready"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status --all output missing %q:\n%s", want, out)
		}
	}
}

func TestAccountStatusRejectsInvalidArgumentCombinations(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"account", "status"},
		{"account", "status", "work", "--all"},
	} {
		out, err := executeWithController(t, root, "", "", &fakeAppController{}, args...)
		if err == nil {
			t.Fatalf("Execute(%v) error = nil, output = %s", args, out)
		}
	}
}

func TestAccountShowPrintsDiagnosticsWithoutToken(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, _ := store.Create("work")
	write(t, filepath.Join(work.Home, "auth.json"), `{"refresh_token":"secret-token"}`)
	stub, _ := stubCodex(t)

	out := execute(t, root, stub, "account", "show", "work")
	for _, want := range []string{"account: work", "auth.json: exists, mode 0600", "recommendation: ready"} {
		if !strings.Contains(out, want) {
			t.Fatalf("show output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "secret-token") {
		t.Fatalf("show leaked token: %s", out)
	}
}

func TestAccountRenameChangesListOutput(t *testing.T) {
	root := t.TempDir()
	execute(t, root, "", "account", "add", "old")

	out := execute(t, root, "", "account", "rename", "old", "new")
	if !strings.Contains(out, "renamed account old to new") {
		t.Fatalf("rename output = %q", out)
	}
	out = execute(t, root, "", "account", "list")
	if strings.Contains(out, "old") || !strings.Contains(out, "new") {
		t.Fatalf("list output after rename = %q", out)
	}
}

func TestAccountRemoveRequiresExactConfirmation(t *testing.T) {
	root := t.TempDir()
	execute(t, root, "", "account", "add", "work")

	out, err := executeWithController(t, root, "", "no\n", &fakeAppController{}, "account", "remove", "work")
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("remove error = %v, output = %s, want cancellation", err, out)
	}
	out = execute(t, root, "", "account", "list")
	if !strings.Contains(out, "work") {
		t.Fatalf("account was removed after rejected confirmation: %s", out)
	}

	out, err = executeWithController(t, root, "", "work\n", &fakeAppController{}, "account", "remove", "work")
	if err != nil {
		t.Fatalf("remove error = %v, output = %s", err, out)
	}
	if !strings.Contains(out, "removed account work") {
		t.Fatalf("remove output = %q", out)
	}
	out = execute(t, root, "", "account", "list")
	if strings.Contains(out, "work") {
		t.Fatalf("account still listed after remove: %s", out)
	}
}

func TestAccountRemoveForceSkipsPrompt(t *testing.T) {
	root := t.TempDir()
	execute(t, root, "", "account", "add", "work")

	out, err := executeWithController(t, root, "", "", &fakeAppController{}, "account", "remove", "work", "--force")
	if err != nil {
		t.Fatalf("remove --force error = %v, output = %s", err, out)
	}
	if strings.Contains(out, "Type work to confirm") || !strings.Contains(out, "removed account work") {
		t.Fatalf("remove --force output = %q", out)
	}
}

func TestInstallCommandCopiesExecutableAndReportsPathAdvice(t *testing.T) {
	root := t.TempDir()
	stub, _ := stubCodex(t)
	targetDir := filepath.Join(t.TempDir(), "bin")

	out := execute(t, root, stub, "install", "--to", targetDir)
	target := filepath.Join(targetDir, "codex-switch")
	alias := filepath.Join(targetDir, "cs")
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("installed binary is empty")
	}
	aliasData, err := os.ReadFile(alias)
	if err != nil {
		t.Fatal(err)
	}
	if len(aliasData) == 0 {
		t.Fatal("installed alias is empty")
	}
	for _, want := range []string{"installed codex-switch to", target, "installed cs to", alias, "add to PATH"} {
		if !strings.Contains(out, want) {
			t.Fatalf("install output missing %q:\n%s", want, out)
		}
	}
}

func TestInstallCommandRefusesExistingTargetWithoutForce(t *testing.T) {
	root := t.TempDir()
	stub, _ := stubCodex(t)
	targetDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(targetDir, "codex-switch"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	out, err := executeWithController(t, root, stub, "", &fakeAppController{}, "install", "--to", targetDir)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("install error = %v, output = %s, want existing target error", err, out)
	}
}

func TestInstallCommandForceOverwritesExistingTarget(t *testing.T) {
	root := t.TempDir()
	stub, _ := stubCodex(t)
	targetDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(targetDir, "codex-switch"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	out := execute(t, root, stub, "install", "--to", targetDir, "--force")
	if !strings.Contains(out, "installed codex-switch to") {
		t.Fatalf("install --force output = %q", out)
	}
	data, err := os.ReadFile(filepath.Join(targetDir, "codex-switch"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) == "old" || len(data) == 0 {
		t.Fatal("target was not overwritten")
	}
}

func TestUpgradeCommandDownloadsReleaseAndInstallsIt(t *testing.T) {
	root := t.TempDir()
	stub, _ := stubCodex(t)
	targetDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(targetDir, "codex-switch"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "cs"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	archive := upgradeArchive(t, "new-binary")
	sum := sha256.Sum256(archive)
	assetName := testUpgradeAssetName(t)
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":"v9.9.9","assets":[{"name":%q,"browser_download_url":"%s/asset"},{"name":"checksums.txt","browser_download_url":"%s/checksums.txt"}]}`, assetName, serverURL, serverURL)
		case "/asset":
			_, _ = w.Write(archive)
		case "/checksums.txt":
			fmt.Fprintf(w, "%x  %s\n", sum, assetName)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	out := execute(t, root, stub, "upgrade", "--api-url", server.URL+"/latest", "--to", targetDir)
	if !strings.Contains(out, "upgraded codex-switch to") || !strings.Contains(out, "v9.9.9") {
		t.Fatalf("upgrade output = %q", out)
	}
	for _, name := range []string{"codex-switch", "cs"} {
		data, err := os.ReadFile(filepath.Join(targetDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "new-binary" {
			t.Fatalf("%s = %q, want new-binary", name, data)
		}
	}
}

func TestZshCompletionOutputRegistersLongAndShortCommands(t *testing.T) {
	out := execute(t, t.TempDir(), "", "completion", "--shell", "zsh")

	if !strings.Contains(out, "#compdef codex-switch cs") {
		t.Fatalf("zsh completion should register codex-switch and cs:\n%s", out[:min(len(out), 500)])
	}
}

func TestBashCompletionOutputRegistersLongAndShortCommands(t *testing.T) {
	out := execute(t, t.TempDir(), "", "completion", "--shell", "bash")

	for _, want := range []string{"complete -o default -F __start_codex-switch codex-switch", "complete -o default -F __start_codex-switch cs"} {
		if !strings.Contains(out, want) {
			t.Fatalf("bash completion missing %q:\n%s", want, out[len(out)-min(len(out), 800):])
		}
	}
}

func TestIsTerminalTreatsRedirectedStdoutAsNonInteractive(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "completion.out")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	original := os.Stdout
	os.Stdout = file
	t.Cleanup(func() {
		os.Stdout = original
	})

	if isTerminal(file) {
		t.Fatal("regular stdout file was treated as an interactive terminal")
	}
}

func TestDoctorReportsGlobalStateAndAccounts(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, _ := store.Create("work")
	write(t, filepath.Join(work.Home, "auth.json"), `{}`)
	stub, _ := stubCodex(t)

	out := execute(t, root, stub, "doctor")
	for _, want := range []string{"state root:", "codex binary:", "codex version: codex-stub 1.0", "accounts: 1", "codex app: not running", "work\tok\tready"} {
		if !strings.Contains(out, want) {
			t.Fatalf("doctor output missing %q:\n%s", want, out)
		}
	}
}

func TestRunPassesAccountHomeToStubCodex(t *testing.T) {
	root := t.TempDir()
	execute(t, root, "", "account", "add", "work")
	stub, capture := stubCodex(t)

	execute(t, root, stub, "run", "work", "--", "exec", "check")

	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	wantHome := filepath.Join(root, "accounts", "work", "home")
	for _, want := range []string{wantHome, `cli_auth_credentials_store="file"`, "exec", "check"} {
		if !strings.Contains(got, want) {
			t.Fatalf("invocation missing %q:\n%s", want, got)
		}
	}
}

func TestConfigPullAndSyncCommands(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, _ := store.Create("work")
	personal, _ := store.Create("personal")
	write(t, filepath.Join(work.Home, "config.toml"), "home = \"${CODEX_HOME}\"\n")
	write(t, filepath.Join(work.Home, "rules", "default.rules"), "rule\n")

	execute(t, root, "", "config", "pull", "work", "--force")
	execute(t, root, "", "config", "sync", "personal")

	data, err := os.ReadFile(filepath.Join(personal.Home, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), personal.Home) {
		t.Fatalf("synced config = %q", data)
	}
}

func TestConfigPullPromptsBeforeReplacingSharedContent(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, _ := store.Create("work")
	write(t, filepath.Join(work.Home, "config.toml"), "new\n")
	write(t, filepath.Join(root, "shared", "config.toml"), "old\n")

	execute(t, root, "", "config", "pull", "work")

	data, err := os.ReadFile(filepath.Join(root, "shared", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new\n" {
		t.Fatalf("shared config = %q", data)
	}
}

func TestContextExportAndImportDryRun(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	work, _ := store.Create("work")
	if _, err := store.Create("personal"); err != nil {
		t.Fatal(err)
	}
	id := "019e1111-1111-7111-8111-111111111111"
	session := `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Continue this task."}]}}` + "\n"
	write(t, filepath.Join(work.Home, "sessions", "rollout-"+id+".jsonl"), session)

	out := execute(t, root, "", "context", "export", "--from", "work", "--session", id)
	if !strings.Contains(out, "work-"+id) {
		t.Fatalf("export output = %q", out)
	}
	out = execute(t, root, "", "context", "import", "--to", "personal", "--transfer", "work-"+id, "--dry-run")
	if !strings.Contains(out, filepath.Join(root, "transfers", "work-"+id, "context.md")) ||
		!strings.Contains(out, "personal") {
		t.Fatalf("dry-run output = %q", out)
	}
}

func TestContextExportFromLocalDefaultAndImportLaunchesTargetWorkspace(t *testing.T) {
	root := t.TempDir()
	localHome := filepath.Join(root, "default-codex")
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	store := account.Store{Root: root}
	if _, err := store.Create("personal"); err != nil {
		t.Fatal(err)
	}
	id := "019e1111-1111-7111-8111-111111111111"
	session := `{"type":"session_meta","payload":{"cwd":"` + filepath.ToSlash(workspace) + `"}}` + "\n" +
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Continue from default account."}]}}` + "\n"
	write(t, filepath.Join(localHome, "sessions", "rollout-"+id+".jsonl"), session)

	out := execute(t, root, "", "context", "export", "--from-local", "--source", localHome, "--session", id)
	if !strings.Contains(out, "local-"+id) {
		t.Fatalf("export output = %q", out)
	}

	stub, capture := stubCodex(t)
	execute(t, root, stub, "context", "import", "--to", "personal", "--transfer", "local-"+id)

	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	copiedContext := filepath.Join(workspace, ".codex-switch-context-local-"+id+".md")
	copied, err := os.ReadFile(copiedContext)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(copied), "Continue from default account.") {
		t.Fatalf("copied context = %q", copied)
	}
	for _, want := range []string{
		filepath.Join(root, "accounts", "personal", "home"),
		"-C",
		workspace,
		copiedContext,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("import invocation missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "--add-dir") {
		t.Fatalf("import invocation should not use --add-dir when context is copied to workspace:\n%s", text)
	}
}

func TestContextImportLaunchesTargetAccountSession(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("personal"); err != nil {
		t.Fatal(err)
	}
	transferID := "work-session"
	dir := filepath.Join(root, "transfers", transferID)
	write(t, filepath.Join(dir, "context.md"), "# Context\n")
	write(t, filepath.Join(dir, "transfer.toml"), "source_cwd = \"\"\n")
	stub, capture := stubCodex(t)

	execute(t, root, stub, "context", "import", "--to", "personal", "--transfer", transferID)

	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{filepath.Join(root, "accounts", "personal", "home"), "--add-dir", dir, filepath.Join(dir, "context.md")} {
		if !strings.Contains(text, want) {
			t.Fatalf("import invocation missing %q:\n%s", want, text)
		}
	}
}

func TestAppLaunchesSelectedAccountWhenDesktopIsStopped(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("work"); err != nil {
		t.Fatal(err)
	}
	stub, capture := stubCodex(t)
	workspace := t.TempDir()
	controller := &fakeAppController{running: false}

	out, err := executeWithController(t, root, stub, "", controller, "app", "work", workspace)
	if err != nil {
		t.Fatalf("app command error = %v, output = %s", err, out)
	}
	if controller.quitCalls != 0 {
		t.Fatalf("quitCalls = %d, want 0", controller.quitCalls)
	}
	assertCodexInvocation(t, capture, filepath.Join(root, "accounts", "work", "home"), "app", workspace)
}

func TestAppDefaultsWorkspaceToCurrentDirectory(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("work"); err != nil {
		t.Fatal(err)
	}
	stub, capture := stubCodex(t)
	workspace := t.TempDir()
	current, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workspace); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(current); err != nil {
			t.Fatal(err)
		}
	})

	out, err := executeWithController(t, root, stub, "", &fakeAppController{}, "app", "work")
	if err != nil {
		t.Fatalf("app command error = %v, output = %s", err, out)
	}
	assertCodexInvocation(t, capture, filepath.Join(root, "accounts", "work", "home"), "app", workspace)
}

func TestAppPromptsBeforeRestartingRunningDesktop(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("work"); err != nil {
		t.Fatal(err)
	}
	stub, capture := stubCodex(t)
	workspace := t.TempDir()
	controller := &fakeAppController{running: true}

	out, err := executeWithController(t, root, stub, "y\n", controller, "app", "work", workspace)
	if err != nil {
		t.Fatalf("app command error = %v, output = %s", err, out)
	}
	if !strings.Contains(out, "Codex App is running") {
		t.Fatalf("output = %q, want confirmation prompt", out)
	}
	if controller.quitCalls != 1 {
		t.Fatalf("quitCalls = %d, want 1", controller.quitCalls)
	}
	assertCodexInvocation(t, capture, filepath.Join(root, "accounts", "work", "home"), "app", workspace)
}

func TestAppForceSkipsPromptAndRestarts(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("work"); err != nil {
		t.Fatal(err)
	}
	stub, capture := stubCodex(t)
	workspace := t.TempDir()
	controller := &fakeAppController{running: true}

	out, err := executeWithController(t, root, stub, "", controller, "app", "work", workspace, "--force")
	if err != nil {
		t.Fatalf("app command error = %v, output = %s", err, out)
	}
	if strings.Contains(out, "[y/N]") {
		t.Fatalf("output = %q, want no prompt under --force", out)
	}
	if controller.quitCalls != 1 {
		t.Fatalf("quitCalls = %d, want 1", controller.quitCalls)
	}
	assertCodexInvocation(t, capture, filepath.Join(root, "accounts", "work", "home"), "app", workspace)
}

func TestAppPromptRejectionDoesNotQuitOrLaunch(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("work"); err != nil {
		t.Fatal(err)
	}
	stub, capture := stubCodex(t)
	controller := &fakeAppController{running: true}

	out, err := executeWithController(t, root, stub, "n\n", controller, "app", "work", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("app command error = %v, output = %s, want cancellation", err, out)
	}
	if controller.quitCalls != 0 {
		t.Fatalf("quitCalls = %d, want 0", controller.quitCalls)
	}
	assertNoCodexInvocation(t, capture)
}

func TestAppQuitTimeoutDoesNotLaunchCodex(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("work"); err != nil {
		t.Fatal(err)
	}
	stub, capture := stubCodex(t)
	controller := &fakeAppController{running: true, quitErr: errors.New("Codex App did not quit within 10s")}

	out, err := executeWithController(t, root, stub, "", controller, "app", "work", t.TempDir(), "--force")
	if err == nil || !strings.Contains(err.Error(), "did not quit") {
		t.Fatalf("app command error = %v, output = %s, want quit timeout", err, out)
	}
	if controller.quitCalls != 1 {
		t.Fatalf("quitCalls = %d, want 1", controller.quitCalls)
	}
	assertNoCodexInvocation(t, capture)
}

func TestAppValidatesWorkspaceBeforeQuitting(t *testing.T) {
	root := t.TempDir()
	store := account.Store{Root: root}
	if _, err := store.Create("work"); err != nil {
		t.Fatal(err)
	}
	stub, capture := stubCodex(t)
	controller := &fakeAppController{running: true}
	missing := filepath.Join(t.TempDir(), "missing")

	out, err := executeWithController(t, root, stub, "", controller, "app", "work", missing, "--force")
	if err == nil || !strings.Contains(err.Error(), "workspace") {
		t.Fatalf("app command error = %v, output = %s, want workspace error", err, out)
	}
	if controller.quitCalls != 0 {
		t.Fatalf("quitCalls = %d, want 0", controller.quitCalls)
	}
	assertNoCodexInvocation(t, capture)
}

func TestCockpitScanMasksCredentialOutput(t *testing.T) {
	root := t.TempDir()
	source := t.TempDir()
	write(t, filepath.Join(source, "codex_accounts", "codex_source-work.json"), cockpitRecord("source-work"))

	out := execute(t, root, "", "import", "cockpit", "scan", "--source", source)
	for _, want := range []string{"source-work", "a***@example.com", "current"} {
		if !strings.Contains(out, want) {
			t.Fatalf("scan output missing %q: %s", want, out)
		}
	}
	for _, secret := range []string{"alice@example.com", "access-secret", "refresh-secret"} {
		if strings.Contains(out, secret) {
			t.Fatalf("scan output exposed %q: %s", secret, out)
		}
	}
}

func TestCockpitScanIncludesBackupsOnlyWhenRequested(t *testing.T) {
	root := t.TempDir()
	source := t.TempDir()
	writeCockpitZip(t, filepath.Join(source, "backups", "saved.zip"), cockpitRecord("backup-only"))

	out := execute(t, root, "", "import", "cockpit", "scan", "--source", source)
	if strings.Contains(out, "backup-only") {
		t.Fatalf("scan included backup without flag: %s", out)
	}
	out = execute(t, root, "", "import", "cockpit", "scan", "--source", source, "--include-backups")
	if !strings.Contains(out, "backup-only") || !strings.Contains(out, "saved.zip") {
		t.Fatalf("scan did not include backup: %s", out)
	}
}

func TestCockpitApplyCreatesManagedAuthenticatedAccount(t *testing.T) {
	root := t.TempDir()
	source := t.TempDir()
	write(t, filepath.Join(source, "codex_accounts", "codex_source-work.json"), cockpitRecord("source-work"))

	out := execute(t, root, "", "import", "cockpit", "apply", "source-work", "--as", "work", "--source", source)
	if !strings.Contains(out, "work") || strings.Contains(out, "access-secret") {
		t.Fatalf("apply output = %s", out)
	}
	auth, err := os.ReadFile(filepath.Join(root, "accounts", "work", "home", "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(auth), "access-secret") {
		t.Fatalf("import did not write credentials: %s", auth)
	}
	out = execute(t, root, "", "account", "list")
	if !strings.Contains(out, "work\tlogged in") {
		t.Fatalf("list output = %s", out)
	}
}

func TestLocalImportScanReportsSafeSummary(t *testing.T) {
	root := t.TempDir()
	source := t.TempDir()
	write(t, filepath.Join(source, "auth.json"), localAuthRecord())

	out := execute(t, root, "", "import", "local", "scan", "--source", source)
	for _, want := range []string{source, "auth.json: exists, mode 0600", "tokens: present", "account_id: present", "recommendation: importable"} {
		if !strings.Contains(out, want) {
			t.Fatalf("local scan output missing %q:\n%s", want, out)
		}
	}
	for _, secret := range []string{"access-secret", "refresh-secret", "id-secret", "account-default"} {
		if strings.Contains(out, secret) {
			t.Fatalf("local scan output exposed %q:\n%s", secret, out)
		}
	}
}

func TestLocalImportApplyCreatesManagedAuthenticatedAccount(t *testing.T) {
	root := t.TempDir()
	source := t.TempDir()
	write(t, filepath.Join(source, "auth.json"), localAuthRecord())

	out := execute(t, root, "", "import", "local", "apply", "--as", "default", "--source", source)
	if !strings.Contains(out, "default") || strings.Contains(out, "access-secret") {
		t.Fatalf("local apply output = %s", out)
	}
	auth, err := os.ReadFile(filepath.Join(root, "accounts", "default", "home", "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(auth), "access-secret") {
		t.Fatalf("import did not write credentials: %s", auth)
	}
	info, err := os.Stat(filepath.Join(root, "accounts", "default", "home", "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("auth.json mode = %04o, want 0600", got)
	}
	out = execute(t, root, "", "account", "list")
	if !strings.Contains(out, "default\tlogged in") {
		t.Fatalf("list output = %s", out)
	}
}

func TestLocalImportApplyRequiresTargetName(t *testing.T) {
	root := t.TempDir()
	source := t.TempDir()
	write(t, filepath.Join(source, "auth.json"), localAuthRecord())

	out, err := executeWithController(t, root, "", "", &fakeAppController{}, "import", "local", "apply", "--source", source)
	if err == nil || !strings.Contains(err.Error(), "--as is required") {
		t.Fatalf("local apply error = %v, output = %s, want --as error", err, out)
	}
}

func execute(t *testing.T, root, binary string, args ...string) string {
	t.Helper()
	out, err := executeWithController(t, root, binary, "y\n", &fakeAppController{}, args...)
	if err != nil {
		t.Fatalf("Execute(%v) error = %v, output = %s", args, err, out)
	}
	return out
}

func executeWithController(t *testing.T, root, binary, input string, controller desktopapp.Controller, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	var stderr bytes.Buffer
	command := newCommand(strings.NewReader(input), &out, &stderr, controller, []string{filepath.Join(t.TempDir(), "Missing.app")})
	base := []string{"--root", root}
	if binary != "" {
		base = append(base, "--codex", binary)
	}
	command.SetArgs(append(base, args...))
	err := command.Execute()
	if err != nil && stderr.Len() > 0 {
		return out.String(), errors.New(err.Error() + ": " + stderr.String())
	}
	return out.String(), err
}

func stubCodex(t *testing.T) (string, string) {
	t.Helper()
	capture := filepath.Join(t.TempDir(), "capture.txt")
	script := filepath.Join(t.TempDir(), "codex")
	body := `#!/bin/sh
if [ "$1" = "--version" ]; then
  printf 'codex-stub 1.0\n'
  exit 0
fi
printf '%s\n' "$CODEX_HOME" > "$CAPTURE"
printf '%s\n' "$@" >> "$CAPTURE"
if [ "$1" = "login" ] && [ "$2" = "status" ]; then
  printf 'logged in\n'
fi
`
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAPTURE", capture)
	return script, capture
}

func assertCodexInvocation(t *testing.T, capture, home string, wantArgs ...string) {
	t.Helper()
	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, home) {
		t.Fatalf("invocation missing home %q:\n%s", home, text)
	}
	for _, want := range wantArgs {
		if !strings.Contains(text, want) {
			t.Fatalf("invocation missing %q:\n%s", want, text)
		}
	}
}

func assertNoCodexInvocation(t *testing.T, capture string) {
	t.Helper()
	if data, err := os.ReadFile(capture); err == nil {
		t.Fatalf("codex was launched unexpectedly:\n%s", data)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

type fakeAppController struct {
	running   bool
	quitErr   error
	quitCalls int
}

func (f *fakeAppController) Running(context.Context) (bool, error) {
	return f.running, nil
}

func (f *fakeAppController) QuitAndWait(context.Context) error {
	f.quitCalls++
	if f.quitErr != nil {
		return f.quitErr
	}
	f.running = false
	return nil
}

func write(t *testing.T, path, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
}

func upgradeArchive(t *testing.T, content string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	data := []byte(content)
	for _, name := range []string{"codex-switch", "cs"} {
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func testUpgradeAssetName(t *testing.T) string {
	t.Helper()
	var osName string
	switch runtime.GOOS {
	case "darwin":
		osName = "Darwin"
	case "linux":
		osName = "Linux"
	default:
		t.Fatalf("unsupported test platform %s", runtime.GOOS)
	}
	return fmt.Sprintf("codex-switch_%s_%s.tar.gz", osName, runtime.GOARCH)
}

func cockpitRecord(id string) string {
	return `{"id":"` + id + `","email":"alice@example.com","account_id":"account-work","token_generation":3,"token_updated_at":1779782400,"tokens":{"access_token":"access-secret","id_token":"id-secret","refresh_token":"refresh-secret"}}`
}

func localAuthRecord() string {
	return `{"tokens":{"id_token":"id-secret","access_token":"access-secret","refresh_token":"refresh-secret","account_id":"account-default"},"last_refresh":"2026-06-02T00:00:00Z"}`
}

func writeCockpitZip(t *testing.T, path, record string) {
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
	if _, err := member.Write([]byte("[" + record + "]")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
