# Local Default Import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `import local scan/apply` to copy default `~/.codex/auth.json` into a new managed account without modifying the default Codex home.

**Architecture:** Create `internal/localimport` for read-only source validation, safe summaries, and target account import. Wire it into the existing `import` command alongside Cockpit. Keep configuration/session import out of scope.

**Tech Stack:** Go 1.22+, Cobra, existing `internal/account`, `internal/fsutil`, Go `testing`.

---

## File Map

- Create `internal/localimport/localimport.go`: scan, validation, safe summary, apply.
- Create `internal/localimport/localimport_test.go`: source safety, validation, import, permissions, no token leak.
- Modify `internal/cli/cli.go`: add `import local scan/apply`.
- Modify `internal/cli/cli_test.go`: local import CLI tests.
- Modify `README.md` and `docs/USAGE.zh-CN.md`: local default import usage.

### Task 1: Local Import Package

**Files:**
- Create: `internal/localimport/localimport.go`
- Create: `internal/localimport/localimport_test.go`

- [ ] **Step 1: Write failing tests**

Cover:

- scan valid auth returns source path, mode, tokens present, account id present;
- scan valid auth with mode `0644` recommends importable but not private;
- missing/malformed/incomplete auth returns errors;
- symlink source dir or symlink auth file is refused;
- import creates a new managed account with `auth.json` mode `0600`;
- import refuses existing target account;
- summary string does not contain token values.

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/localimport`

Expected: FAIL because package implementation is missing.

- [ ] **Step 3: Implement package**

Add:

```go
type Scanner struct { Source string }
type Summary struct { Source string; AuthPath string; Mode string; Private bool; TokensPresent bool; AccountIDPresent bool; Recommendation string }
func (s Scanner) Scan() (Summary, error)
func (s Scanner) Import(toolRoot, targetName string) (account.Account, error)
```

Validate JSON with required token fields. Copy original bytes to target with
`fsutil.AtomicWrite(..., 0600)`.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/localimport`

Expected: PASS.

### Task 2: CLI Wiring

**Files:**
- Modify: `internal/cli/cli.go`
- Modify: `internal/cli/cli_test.go`

- [ ] **Step 1: Write failing CLI tests**

Cover:

```bash
import local scan --source <dir>
import local apply --source <dir> --as default
import local apply --source <dir>           # --as required
```

Verify output contains safe summary/import message and never token values.

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/cli`

Expected: FAIL because local import command is not wired.

- [ ] **Step 3: Implement CLI**

Add `local` subcommand under existing `importCommand`:

```bash
codex-switch import local scan [--source <dir>]
codex-switch import local apply --as <name> [--source <dir>]
```

Default source uses `~/.codex`. Use existing `expandUserPath` helper for
`--source`.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/cli`

Expected: PASS.

### Task 3: Documentation

**Files:**
- Modify: `README.md`
- Modify: `docs/USAGE.zh-CN.md`

- [ ] **Step 1: Document local import**

Add examples:

```bash
codex-switch import local scan
codex-switch import local apply --as default
```

Document that it copies only `auth.json`, writes target mode `0600`, and does
not modify `~/.codex`.

- [ ] **Step 2: Verify docs**

Run:

```bash
rg -n 'import local|默认账号|~/.codex|auth.json|0600' README.md docs/USAGE.zh-CN.md
git diff --check
```

Expected: references exist and no whitespace issues.

### Task 4: Full Verification And Integration

**Files:**
- All above.

- [ ] **Step 1: Format sources**

Run:

```bash
gofmt -w internal/localimport/localimport.go internal/localimport/localimport_test.go \
  internal/cli/cli.go internal/cli/cli_test.go
```

- [ ] **Step 2: Run verification**

Run:

```bash
go test ./...
go vet ./...
go build -o /private/tmp/codex-switch-local-import-bin ./cmd/codex-switch
git diff --check
```

Expected: all commands exit 0.

- [ ] **Step 3: Manual smoke**

Run against the real default source:

```bash
/private/tmp/codex-switch-local-import-bin import local scan
```

Only import into a temporary root:

```bash
/private/tmp/codex-switch-local-import-bin --root /private/tmp/codex-switch-local-import-smoke import local apply --as default-local
```

- [ ] **Step 4: Commit implementation**

Commit with:

```bash
git commit -m "feat: import local default codex account"
```
