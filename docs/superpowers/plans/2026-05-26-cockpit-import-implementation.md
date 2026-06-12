# Cockpit Codex Import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Extend `codex-switch` with read-only discovery and safe one-account import of Codex credential snapshots stored by Cockpit Tools.

**Architecture:** A new `internal/cockpit` package reads only expected JSON and ZIP paths beneath an explicit source root, retains credentials internally while exposing masked scan metadata, chooses the freshest snapshot for each account, and writes converted Codex `auth.json` through the existing secure account/filesystem APIs. The Cobra layer supplies `import cockpit scan/apply` without logging secret material.

**Tech Stack:** Go 1.22 standard library (`archive/zip`, `encoding/json`, `time`, `os`) and existing Cobra CLI.

---

### Task 1: Current Cockpit Record Scanner

**Files:**
- Create: `internal/cockpit/cockpit.go`
- Create: `internal/cockpit/cockpit_test.go`
- Create: `internal/cockpit/testdata/current-record.json`

- [ ] **Step 1: Write failing tests** for scanning `codex_accounts/codex_*.json`, source-root and record symlink refusal, masked email metadata, malformed/incomplete record handling, and deterministic current-record ordering.
- [ ] **Step 2: Verify red:** run `go test ./internal/cockpit` and confirm missing scanner APIs fail.
- [ ] **Step 3: Implement minimum current-record parsing** with bounded reads, strict required credential field validation, symlink rejection, masked metadata, and private token retention inside the package.
- [ ] **Step 4: Verify green:** run `go test ./internal/cockpit`.
- [ ] **Step 5: Commit:** `git add internal/cockpit && git commit -m "feat: scan cockpit codex account records"`.

### Task 2: Backup Discovery, Deduplication, And Import Conversion

**Files:**
- Modify: `internal/cockpit/cockpit.go`
- Modify: `internal/cockpit/cockpit_test.go`

- [ ] **Step 1: Write failing tests** for opt-in `backups/*.zip` `accounts/codex.json` scanning, generation/update-time/current-source deduplication, unknown record rejection, exact official-auth JSON conversion, `0600` target credentials, and rejection of existing managed accounts.
- [ ] **Step 2: Verify red:** run `go test ./internal/cockpit` and confirm the new behaviors fail.
- [ ] **Step 3: Implement backup parsing, snapshot selection, and `Import`** via `account.Store.Create` plus `fsutil.AtomicWrite`; rollback only a newly created account directory if credential serialization/write fails.
- [ ] **Step 4: Verify green:** run `go test ./internal/cockpit ./internal/account ./internal/fsutil`.
- [ ] **Step 5: Commit:** `git add internal/cockpit && git commit -m "feat: import cockpit credentials into account homes"`.

### Task 3: CLI Commands And Documentation

**Files:**
- Modify: `internal/cli/cli.go`
- Modify: `internal/cli/cli_test.go`
- Modify: `README.md`

- [ ] **Step 1: Write failing command tests** for `import cockpit scan`, `--source`, `--include-backups`, `apply <source-id> --as <name>`, masked output, and absence of token text in command output.
- [ ] **Step 2: Verify red:** run `go test ./internal/cli`.
- [ ] **Step 3: Wire the command tree and document usage/safety**, ensuring only masked metadata is formatted and imported files are described as private local credentials.
- [ ] **Step 4: Verify green:** run `go test ./internal/cli ./internal/cockpit`.
- [ ] **Step 5: Commit:** `git add internal/cli README.md && git commit -m "feat: add cockpit import commands"`.

### Task 4: Final Validation

**Files:**
- Modify only if verification reveals a defect in files above.

- [ ] **Step 1: Format all changed Go files** using `gofmt -w internal/cockpit internal/cli`.
- [ ] **Step 2: Run full automated checks:** `go test ./...`, `go vet ./...`, and `go build ./cmd/codex-switch`.
- [ ] **Step 3: Build and execute the CLI against a temporary Cockpit fixture source** containing current and ZIP records; confirm scan output masks email/token data and imported `auth.json` has private permissions.
- [ ] **Step 4: Run `git diff --check` and inspect branch status before merging.**
