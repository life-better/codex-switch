# Install And Account Management Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add self-install support plus safe managed-account show, rename, and remove commands.

**Architecture:** Keep filesystem lifecycle logic in focused packages: `internal/install` for copying the current executable and PATH advice, `internal/account` for rename/remove store operations, and `internal/cli` for prompts and formatting. Reuse existing diagnostic account output for `account show`.

**Tech Stack:** Go 1.22+, Cobra, existing `internal/account`, `internal/diagnostic`, `internal/fsutil`.

---

## File Map

- Create `internal/install/install.go`: self-install copy logic and PATH advice.
- Create `internal/install/install_test.go`: install destination, force, permissions, PATH checks.
- Modify `internal/account/account.go`: add `Show`, `Rename`, and `Remove`.
- Modify `internal/account/account_test.go`: account lifecycle tests.
- Modify `internal/cli/cli.go`: add `install`, `account show`, `account rename`, `account remove`.
- Modify `internal/cli/cli_test.go`: CLI prompt, force, and output tests.
- Modify `README.md` and `docs/USAGE.zh-CN.md`: usage documentation.

### Task 1: Install Package

**Files:**
- Create: `internal/install/install.go`
- Create: `internal/install/install_test.go`

- [ ] **Step 1: Write failing tests**

Cover:

- default target path resolves to `<home>/.local/bin/codex-switch`;
- install creates missing directory and copies source bytes;
- installed file has executable permissions;
- existing target is refused without `force`;
- `force` overwrites existing target;
- PATH advice detects target directory present or missing.

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/install`

Expected: FAIL because package implementation is missing.

- [ ] **Step 3: Implement install logic**

Add:

```go
type Options struct { Source, TargetDir, Home, PathEnv string; Force bool }
type Result struct { TargetPath string; InPath bool; PathAdvice string }
func Run(opts Options) (Result, error)
```

Use `os.Executable` when `Source` is empty and `os.UserHomeDir` when `Home`
is empty. Copy via temp file and rename; set mode `0755`.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/install`

Expected: PASS.

### Task 2: Account Store Lifecycle

**Files:**
- Modify: `internal/account/account.go`
- Modify: `internal/account/account_test.go`

- [ ] **Step 1: Write failing tests**

Cover:

- `Rename("old", "new")` moves the directory and updates `account.toml`;
- rename refuses invalid new name, missing source, and existing target;
- rename preserves `home/auth.json`;
- `Remove(name)` deletes only the account directory and leaves shared/transfers;
- remove refuses missing accounts;
- `Show(name)` returns the same account metadata without reading token content.

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/account`

Expected: FAIL because methods are missing.

- [ ] **Step 3: Implement store methods**

Use existing validation and managed root paths. Do not follow or remove
anything outside `Root/accounts/<name>`.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/account`

Expected: PASS.

### Task 3: CLI Commands

**Files:**
- Modify: `internal/cli/cli.go`
- Modify: `internal/cli/cli_test.go`

- [ ] **Step 1: Write failing CLI tests**

Cover:

- `install --to <dir>` writes a runnable binary copy and prints target path;
- install refuses existing target without `--force`;
- install prints PATH advice when target dir is absent from PATH;
- `account show <name>` prints diagnostic account info and no token;
- `account rename old new` changes list output;
- `account remove name` cancels unless exact name is typed;
- `account remove name --force` removes without prompt.

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/cli`

Expected: FAIL because commands are not wired.

- [ ] **Step 3: Implement CLI wiring**

Add root `install` command with `--to` and `--force`.

Add account subcommands:

```bash
account show <name>
account rename <old> <new>
account remove <name> [--force]
```

Use exact typed confirmation for remove. Reuse `printAccountReport` for show.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/cli`

Expected: PASS.

### Task 4: Documentation

**Files:**
- Modify: `README.md`
- Modify: `docs/USAGE.zh-CN.md`

- [ ] **Step 1: Document commands**

Add examples:

```bash
./codex-switch install
./codex-switch install --to /usr/local/bin --force
codex-switch completion zsh
codex-switch account show rex
codex-switch account rename old new
codex-switch account remove rex
```

Document that `install` does not edit shell rc files and that `remove`
deletes credentials after confirmation.

- [ ] **Step 2: Verify docs**

Run:

```bash
rg -n 'install|completion|account show|account rename|account remove|PATH|--force' README.md docs/USAGE.zh-CN.md
git diff --check
```

Expected: references exist and no whitespace issues.

### Task 5: Full Verification And Integration

**Files:**
- All above.

- [ ] **Step 1: Format sources**

Run:

```bash
gofmt -w internal/install/install.go internal/install/install_test.go \
  internal/account/account.go internal/account/account_test.go \
  internal/cli/cli.go internal/cli/cli_test.go
```

- [ ] **Step 2: Run verification**

Run:

```bash
go test ./...
go vet ./...
go build -o /private/tmp/codex-switch-install-bin ./cmd/codex-switch
git diff --check
```

Expected: all commands exit 0.

- [ ] **Step 3: Manual smoke**

Run:

```bash
/private/tmp/codex-switch-install-bin install --to /private/tmp/codex-switch-install-test --force
/private/tmp/codex-switch-install-test/codex-switch --help
```

- [ ] **Step 4: Commit implementation**

Commit with:

```bash
git commit -m "feat: add install and account lifecycle commands"
```
