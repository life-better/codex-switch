# Codex Switch Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Go CLI that launches isolated Codex account homes, synchronizes explicitly shared configuration, and imports exported session context into a new account session.

**Architecture:** A Cobra CLI calls focused internal packages for account path ownership, secure file operations, Codex process execution, shared-configuration projection, and context transfer. Every managed Codex launch passes an account-specific `CODEX_HOME` and a forced file-credential-store configuration; context transfer parses rollout JSONL into protected Markdown artifacts instead of editing Codex databases.

**Tech Stack:** Go 1.22, Cobra, standard-library filesystem/process/JSON packages, Go `testing`.

---

### Task 1: Module And Secure Account Storage

**Files:**
- Create: `codex-switch/go.mod`
- Create: `codex-switch/internal/fsutil/fsutil.go`
- Create: `codex-switch/internal/fsutil/fsutil_test.go`
- Create: `codex-switch/internal/account/account.go`
- Create: `codex-switch/internal/account/account_test.go`

- [ ] **Step 1: Write failing tests** for account name validation, secure root/home creation, duplicate rejection, sorted account listing, and authentication-presence reporting without file content.
- [ ] **Step 2: Run tests to verify they fail:** `cd codex-switch && go test ./internal/account ./internal/fsutil`.
- [ ] **Step 3: Implement minimal secure directory/atomic file helpers and the account store API** (`Create`, `Require`, and `List`).
- [ ] **Step 4: Run tests to verify they pass:** `cd codex-switch && go test ./internal/account ./internal/fsutil`.
- [ ] **Step 5: Commit:** `git add codex-switch/go.mod codex-switch/internal && git commit -m "feat: add secure codex account storage"`.

### Task 2: Managed Codex Launcher

**Files:**
- Create: `codex-switch/internal/codex/launcher.go`
- Create: `codex-switch/internal/codex/launcher_test.go`

- [ ] **Step 1: Write failing tests** using a stub executable to capture `CODEX_HOME` and arguments for login, normal run, and context-import launches; cover the mandatory `-c cli_auth_credentials_store="file"` injection and rejection of a conflicting pass-through override.
- [ ] **Step 2: Run tests to verify they fail:** `cd codex-switch && go test ./internal/codex`.
- [ ] **Step 3: Implement the process launcher** with inherited I/O, account home environment injection, mandatory credential-store enforcement, and child exit-code preservation.
- [ ] **Step 4: Run tests to verify they pass:** `cd codex-switch && go test ./internal/codex`.
- [ ] **Step 5: Commit:** `git add codex-switch/internal/codex && git commit -m "feat: run codex in isolated account homes"`.

### Task 3: Shared Configuration Projection

**Files:**
- Create: `codex-switch/internal/sharedconfig/sharedconfig.go`
- Create: `codex-switch/internal/sharedconfig/sharedconfig_test.go`

- [ ] **Step 1: Write failing tests** for allowlisted pull/sync of `config.toml`, `rules/`, and `skills/`; exclusion of auth/state paths; backup creation; and `${CODEX_HOME}` expansion into target account homes.
- [ ] **Step 2: Run tests to verify they fail:** `cd codex-switch && go test ./internal/sharedconfig`.
- [ ] **Step 3: Implement allowlisted copying, backups, and atomic projection** using `fsutil`; expose pull/sync operations required by the CLI.
- [ ] **Step 4: Run tests to verify they pass:** `cd codex-switch && go test ./internal/sharedconfig`.
- [ ] **Step 5: Commit:** `git add codex-switch/internal/sharedconfig && git commit -m "feat: synchronize shared codex configuration"`.

### Task 4: Safe Context Transfer

**Files:**
- Create: `codex-switch/internal/transfer/transfer.go`
- Create: `codex-switch/internal/transfer/transfer_test.go`
- Create: `codex-switch/internal/transfer/testdata/session.jsonl`

- [ ] **Step 1: Write failing tests** for locating a session UUID below an account `sessions/` tree, extracting readable user/assistant JSONL events, writing a `0600` Markdown artifact and metadata, failing on empty readable content, and constructing dry-run/import launch details.
- [ ] **Step 2: Run tests to verify they fail:** `cd codex-switch && go test ./internal/transfer`.
- [ ] **Step 3: Implement deterministic export and new-session import planning** without touching session indexes or SQLite state.
- [ ] **Step 4: Run tests to verify they pass:** `cd codex-switch && go test ./internal/transfer`.
- [ ] **Step 5: Commit:** `git add codex-switch/internal/transfer && git commit -m "feat: export and import codex session context"`.

### Task 5: CLI Wiring And Documentation

**Files:**
- Create: `codex-switch/cmd/codex-switch/main.go`
- Create: `codex-switch/internal/cli/cli.go`
- Create: `codex-switch/internal/cli/cli_test.go`
- Create: `codex-switch/README.md`

- [ ] **Step 1: Write failing command tests** for `account add/list`, `login`, `run`, `config pull/sync`, `context export/import --dry-run`, global `--root`/`--codex`, and clear usage errors.
- [ ] **Step 2: Run tests to verify they fail:** `cd codex-switch && go test ./internal/cli`.
- [ ] **Step 3: Wire Cobra commands to the internal packages and document installation, account isolation, shared-config safety, and transfer sensitivity.**
- [ ] **Step 4: Run command tests and full suite:** `cd codex-switch && go test ./...`.
- [ ] **Step 5: Commit:** `git add codex-switch/cmd codex-switch/internal/cli codex-switch/README.md && git commit -m "feat: add codex switch command line interface"`.

### Task 6: Final Verification

**Files:**
- Modify only if verification exposes an issue in files above.

- [ ] **Step 1: Format code:** `cd codex-switch && gofmt -w cmd internal`.
- [ ] **Step 2: Run unit and integration coverage:** `cd codex-switch && go test ./...`.
- [ ] **Step 3: Run static analysis and build:** `cd codex-switch && go vet ./... && go build ./cmd/codex-switch`.
- [ ] **Step 4: Exercise the built CLI against a temporary root and stub Codex executable** to confirm no default `~/.codex/auth.json` mutation is needed and imported context launches in a target home.
- [ ] **Step 5: Review `git diff --check` and `git status`, then commit any formatting or test-only corrections with a focused message.**
