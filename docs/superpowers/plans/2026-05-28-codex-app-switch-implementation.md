# Codex App Account Switch Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `codex-switch app <account-name> [workspace-path] [--force]` for safely relaunching Codex Desktop under one managed account on macOS.

**Architecture:** Extend the existing Codex launcher with an App invocation that preserves isolated `CODEX_HOME`. Add a focused desktop lifecycle package for macOS detection and graceful quit/wait behavior, then wire CLI prompting, workspace validation, and documentation around those components.

**Tech Stack:** Go 1.22+, Cobra, `os/exec`, macOS `osascript`, Go `testing`.

---

## File Map

- Modify `internal/codex/launcher.go`: add the official `codex app` managed launch method.
- Modify `internal/codex/launcher_test.go`: verify App arguments and isolated environment.
- Create `internal/app/app.go`: expose desktop controller interface and macOS implementation with an injectable command runner, clock, and timeout.
- Create `internal/app/app_test.go`: cover running detection, graceful quit polling, timeout, and unsupported platforms.
- Modify `internal/cli/cli.go`: add the `app` subcommand, dependency injection for controller tests, prompt/force behavior, and workspace resolution.
- Modify `internal/cli/cli_test.go`: cover command interaction and launch/no-launch behavior with a fake controller.
- Modify `README.md` and `docs/USAGE.zh-CN.md`: document desktop switching and the one-active-App limitation.

### Task 1: Managed Codex App Invocation

**Files:**
- Modify: `internal/codex/launcher.go`
- Modify: `internal/codex/launcher_test.go`

- [ ] **Step 1: Write the failing launcher test**

Add a test equivalent to:

```go
func TestAppUsesAccountHomeAndWorkspace(t *testing.T) {
	launcher, output := stubLauncher(t)
	err := launcher.App(context.Background(), "/private/home", "/private/project")
	if err != nil {
		t.Fatal(err)
	}
	env, args := readInvocation(t, output)
	want := []string{"-c", `cli_auth_credentials_store="file"`, "app", "/private/project"}
	// assert env and args
}
```

- [ ] **Step 2: Run the package test to verify RED**

Run: `go test ./internal/codex`

Expected: FAIL because `Launcher.App` is not defined.

- [ ] **Step 3: Implement minimal App method**

Add:

```go
func (l Launcher) App(ctx context.Context, home, workspace string) error {
	return l.execute(ctx, home, []string{"-c", credentialConfig, "app", workspace})
}
```

- [ ] **Step 4: Run test to verify GREEN**

Run: `go test ./internal/codex`

Expected: PASS.

### Task 2: Desktop Lifecycle Controller

**Files:**
- Create: `internal/app/app.go`
- Create: `internal/app/app_test.go`

- [ ] **Step 1: Write failing controller tests**

Define tests against the intended API:

```go
func TestControllerQuitAndWaitStopsAfterAppExits(t *testing.T) { /* fake osascript responses */ }
func TestControllerQuitAndWaitTimesOutWithoutKilling(t *testing.T) { /* app remains true */ }
func TestControllerRejectsUnsupportedPlatform(t *testing.T) { /* platform linux */ }
```

The fake runner must prove that the quit script targets `com.openai.codex`
and that no force-termination command is executed.

- [ ] **Step 2: Run the new package tests to verify RED**

Run: `go test ./internal/app`

Expected: FAIL because the package/API is not implemented.

- [ ] **Step 3: Implement the minimal controller**

Implement:

```go
type Controller interface {
	Running(context.Context) (bool, error)
	QuitAndWait(context.Context) error
}

func NewController() Controller
```

The implementation:

- rejects non-`darwin` platforms clearly;
- invokes `osascript` to check for application process bundle identifier
  `com.openai.codex`;
- invokes `osascript` to request `tell application id "com.openai.codex" to quit`;
- polls `Running` on an injectable interval until an injectable timeout;
- returns a timeout error without issuing a kill command.

- [ ] **Step 4: Run controller tests to verify GREEN**

Run: `go test ./internal/app`

Expected: PASS.

### Task 3: CLI Command And Interaction

**Files:**
- Modify: `internal/cli/cli.go`
- Modify: `internal/cli/cli_test.go`

- [ ] **Step 1: Write failing CLI tests**

Use a fake App controller and existing stub Codex executable to cover:

```go
func TestAppLaunchesSelectedAccountWhenDesktopIsStopped(t *testing.T) {}
func TestAppPromptsBeforeRestartingRunningDesktop(t *testing.T) {}
func TestAppForceSkipsPromptAndRestarts(t *testing.T) {}
func TestAppQuitTimeoutDoesNotLaunchCodex(t *testing.T) {}
func TestAppValidatesWorkspaceBeforeQuitting(t *testing.T) {}
```

The invocation assertion must include the target account home, `app`, and
absolute workspace path.

- [ ] **Step 2: Run CLI tests to verify RED**

Run: `go test ./internal/cli`

Expected: FAIL because the `app` command and injected controller constructor
do not yet exist.

- [ ] **Step 3: Wire the command**

Introduce an internal command constructor used by tests:

```go
func New(stdin io.Reader, stdout, stderr io.Writer) *cobra.Command {
	return newCommand(stdin, stdout, stderr, app.NewController())
}
```

Add `appCommand(opts)` with:

- args `<account-name> [workspace-path]`;
- `--force` flag;
- account existence validation;
- workspace default to current directory and validation as an existing
  directory before touching the running App;
- prompt `Codex App is running. Quit it and launch account <name>? [y/N] `;
- cancellation for non-`y`, EOF, or blank input;
- `QuitAndWait` followed by `opts.launcher().App(...)` only after successful
  confirmation/forced graceful exit.

- [ ] **Step 4: Run CLI tests to verify GREEN**

Run: `go test ./internal/cli`

Expected: PASS.

### Task 4: User Documentation

**Files:**
- Modify: `README.md`
- Modify: `docs/USAGE.zh-CN.md`

- [ ] **Step 1: Add desktop command documentation**

Document:

```bash
./codex-switch app rex ~/Documents/project-a
./codex-switch app sclihuiming ~/Documents/project-a --force
```

Explain confirmation, `--force` meaning graceful restart without a prompt,
macOS-only process management, one-active-App limitation, and the distinction
between per-account Codex homes and shared Electron UI state.

- [ ] **Step 2: Verify documentation syntax and references**

Run:

```bash
rg -n 'codex-switch app|--force|Codex App|macOS|Application Support/Codex' README.md docs/USAGE.zh-CN.md
git diff --check
```

Expected: the documentation contains all documented boundaries and no
whitespace errors.

### Task 5: Full Verification And Commit

**Files:**
- All files above.

- [ ] **Step 1: Format Go sources**

Run:

```bash
gofmt -w internal/codex/launcher.go internal/codex/launcher_test.go \
  internal/app/app.go internal/app/app_test.go internal/cli/cli.go \
  internal/cli/cli_test.go
```

- [ ] **Step 2: Run verification**

Run:

```bash
go test ./...
go vet ./...
go build -o /private/tmp/codex-switch-app-bin ./cmd/codex-switch
git diff --check
```

Expected: every command exits successfully.

- [ ] **Step 3: Avoid destructive GUI smoke testing in active sessions**

Do not automatically launch or quit the installed Codex App while this
development session is in use. Report the exact manual smoke commands after
automated verification.

- [ ] **Step 4: Commit implementation**

Commit only the `codex-switch` feature paths with a message such as:

```bash
git commit -m "feat: launch codex app with managed accounts"
```
