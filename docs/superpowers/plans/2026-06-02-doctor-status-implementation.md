# Doctor And Account Status Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add lightweight read-only `doctor` and `account status` diagnostics for Codex binary, App state, managed account homes, auth file modes, and account-scoped login status.

**Architecture:** Extend `internal/codex` with captured `--version` and `login status` helpers. Add `internal/diagnostic` as a pure diagnostic/report layer that composes account storage, Codex checks, and App running state. Wire CLI commands and documentation without adding automatic fixes.

**Tech Stack:** Go 1.22+, Cobra, Go `testing`, existing `internal/account`, `internal/app`, and `internal/codex`.

---

## File Map

- Modify `internal/codex/launcher.go`: add captured `Version` and `LoginStatus` methods.
- Modify `internal/codex/launcher_test.go`: verify captured output, managed `CODEX_HOME`, and file credential store config.
- Create `internal/diagnostic/diagnostic.go`: report types, status aggregation, auth mode checks, global doctor and account status logic.
- Create `internal/diagnostic/diagnostic_test.go`: unit coverage for auth, login status, app state, and recommendations.
- Modify `internal/cli/cli.go`: add `doctor` and `account status`.
- Modify `internal/cli/cli_test.go`: CLI output and argument validation.
- Modify `README.md` and `docs/USAGE.zh-CN.md`: usage and troubleshooting documentation.

### Task 1: Captured Codex Checks

**Files:**
- Modify: `internal/codex/launcher.go`
- Modify: `internal/codex/launcher_test.go`

- [ ] **Step 1: Write failing tests**

Add tests for:

```go
launcher.Version(ctx)
launcher.LoginStatus(ctx, home)
```

The stub executable should emit predictable output and capture args/env.

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/codex`

Expected: FAIL because the methods do not exist.

- [ ] **Step 3: Implement captured helpers**

Use `exec.CommandContext` with managed env. Do not inherit stdio. Return
captured combined output and wrapped execution error.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/codex`

Expected: PASS.

### Task 2: Diagnostic Report Layer

**Files:**
- Create: `internal/diagnostic/diagnostic.go`
- Create: `internal/diagnostic/diagnostic_test.go`

- [ ] **Step 1: Write failing tests**

Cover:

- account with missing `auth.json` is error with login recommendation;
- account with `auth.json` mode `0600` and successful login is ready;
- account with `auth.json` mode `0644` is warn;
- login status failure is error;
- token material in auth file is never present in report strings;
- doctor includes binary version, account count, and App running state;
- aggregate exit status is non-zero for warn/error.

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/diagnostic`

Expected: FAIL because the package does not exist.

- [ ] **Step 3: Implement diagnostic package**

Create:

```go
type Level string // ok, warn, error
type Codex interface { Version(context.Context) (string, error); LoginStatus(context.Context, string) (string, error) }
type App interface { Running(context.Context) (bool, error) }
type Checker struct { Root string; Binary string; Codex Codex; App App }
func (c Checker) Doctor(context.Context) DoctorReport
func (c Checker) AccountStatus(context.Context, string) AccountReport
func (c Checker) AccountStatuses(context.Context) []AccountReport
func HasProblems(...reports) bool
```

Keep report data structured. Formatting can live in CLI or helper methods.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/diagnostic`

Expected: PASS.

### Task 3: CLI Wiring

**Files:**
- Modify: `internal/cli/cli.go`
- Modify: `internal/cli/cli_test.go`

- [ ] **Step 1: Write failing CLI tests**

Cover:

```go
codex-switch doctor
codex-switch account status work
codex-switch account status --all
codex-switch account status        # error
codex-switch account status work --all # error
```

Use fake diagnostics via injected dependencies or stub Codex executables.

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/cli`

Expected: FAIL because commands are not wired.

- [ ] **Step 3: Implement CLI output and exit behavior**

Add commands:

```bash
doctor
account status <name>
account status --all
```

Print compact human-readable reports. Return an error when any report is warn
or error so shell exit code is non-zero.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/cli`

Expected: PASS.

### Task 4: Documentation

**Files:**
- Modify: `README.md`
- Modify: `docs/USAGE.zh-CN.md`

- [ ] **Step 1: Document usage**

Add examples:

```bash
./codex-switch doctor
./codex-switch account status rex
./codex-switch account status --all
```

Explain that diagnostics are read-only and may recommend device login.

- [ ] **Step 2: Verify docs**

Run:

```bash
rg -n 'doctor|account status|auth.json|device-auth|read-only|诊断' README.md docs/USAGE.zh-CN.md
git diff --check
```

Expected: references exist and no whitespace issues.

### Task 5: Full Verification And Integration

**Files:**
- All above.

- [ ] **Step 1: Format sources**

Run:

```bash
gofmt -w internal/codex/launcher.go internal/codex/launcher_test.go \
  internal/diagnostic/diagnostic.go internal/diagnostic/diagnostic_test.go \
  internal/cli/cli.go internal/cli/cli_test.go
```

- [ ] **Step 2: Run full verification**

Run:

```bash
go test ./...
go vet ./...
go build -o /private/tmp/codex-switch-doctor-bin ./cmd/codex-switch
git diff --check
```

Expected: all commands exit 0.

- [ ] **Step 3: Manual smoke**

Run:

```bash
./codex-switch doctor
./codex-switch account status --all
```

Do not paste token values; verify output contains none.

- [ ] **Step 4: Commit implementation**

Commit with:

```bash
git commit -m "feat: add doctor and account status diagnostics"
```
