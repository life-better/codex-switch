# Codex Switch Design

**Date:** 2026-05-26
**Status:** Approved
**Implementation language:** Go

## Goal

Build a command-line tool named `codex-switch` that runs multiple Codex
accounts concurrently by assigning each account a distinct `CODEX_HOME`.
The tool also projects selected shared configuration into account homes and
transfers useful conversation context from one account into a new session
under another account.

## Confirmed Decisions

- Use one private `CODEX_HOME` per account rather than swapping
  `~/.codex/auth.json`.
- Force Codex file-based credential storage for managed accounts; keyring
  storage is outside version 1 because it may not be isolated by
  `CODEX_HOME`.
- Allow multiple accounts to run at the same time.
- Support both shared configuration and cross-account context transfer.
- A transferred conversation creates a new Codex session in the target
  account; retaining the original session ID or making native `codex resume`
  work across accounts is not required.
- Implement the standalone CLI in Go.

## Non-Goals For Version 1

- Do not replace the user's default `~/.codex/auth.json`.
- Do not modify Codex-owned SQLite state, history indexes, or session indexes.
- Do not share authentication, cache, logs, plugin runtime state, or Codex
  session state between accounts.
- Do not guarantee compatible parsing of every historical or future Codex
  session format. Unsupported session records must fail with a useful error.
- Do not provide a GUI or integrate directly into `cockpit-tools`.

## Storage Layout

The tool stores its state below a configurable root, defaulting to
`~/.codex-switch`:

```text
~/.codex-switch/
  config.toml
  accounts/
    work/
      account.toml
      home/                  # CODEX_HOME for work
    personal/
      account.toml
      home/                  # CODEX_HOME for personal
  shared/
    config.toml              # template projected as each home/config.toml
    rules/
    skills/
  transfers/
    <transfer-id>/
      transfer.toml
      context.md
```

The tool state directory and every account directory are created with
directory permission `0700`. Files containing credentials or transferred
content are created with mode `0600` where the operating system supports Unix
permissions.

## CLI Surface

The binary is named `codex-switch`; documentation may show `cs` as an
optional shell alias but the binary need not install that alias.

```bash
codex-switch account add <name>
codex-switch account list
codex-switch login <name> [-- <codex login arguments>]
codex-switch run <name> [-- <codex arguments>]

codex-switch config pull <name> [--force]
codex-switch config sync <name>
codex-switch config sync --all

codex-switch context export --from <name> --session <session-id>
codex-switch context import --to <name> --transfer <transfer-id>
```

Global options:

```bash
--root <path>       Override ~/.codex-switch for testing or custom installs.
--codex <path>      Override the codex executable resolved from PATH.
```

### Account Commands

`account add <name>` accepts names matching `[A-Za-z0-9][A-Za-z0-9._-]*`.
It rejects duplicate names and creates the private home directory. It does
not log in automatically.

`account list` reports known accounts and whether an `auth.json` file is
present, without reading or printing token data.

`login <name>` executes `codex login` with `CODEX_HOME` set to the selected
account home. It also injects the Codex configuration override
`cli_auth_credentials_store="file"` so login state is kept within that home
rather than a system credential store. Arguments after `--` are passed only
to `codex login`.

`run <name>` executes Codex in the selected account environment. With no
arguments after `--`, it starts the interactive Codex CLI. With arguments, it
passes them through unchanged after injecting the same mandatory
`cli_auth_credentials_store="file"` override, for example:

```bash
codex-switch run work -- exec "review this repository"
```

The launcher inherits the user's terminal streams and exit status. Different
accounts do not acquire a shared runtime lock, so their Codex processes can
run concurrently.

### Shared Configuration Commands

Only these paths are in the version 1 sharing allowlist:

```text
config.toml
rules/
skills/
```

All other account-home paths, including `auth.json`, `sessions/`,
`history.jsonl`, `session_index.jsonl`, `*.sqlite`, `plugins/`, `cache/`, and
`log/`, are excluded regardless of requested input.

`config pull <name>` copies allowlisted content from one account home into
`shared/`, after confirmation unless `shared/` is empty or `--force` was
passed. Before replacement, it backs up existing shared content under a
timestamped backup directory.

`config sync <name>` and `config sync --all` project shared allowlisted
content into target account homes using temporary paths followed by atomic
rename. Existing projected paths are backed up before replacement.

`shared/config.toml` is a template. During sync, the exact placeholder
`${CODEX_HOME}` is expanded to the target account home's absolute path. This
supports configuration such as MCP-server environment values without making
one account reference another account's home. The sync operation does not
attempt general TOML transformation.

### Context Transfer Commands

`context export` locates the source session under the source account's
`home/sessions/` directory by session UUID. It reads the rollout JSONL and
creates a transfer artifact containing:

- Source account and session ID.
- Source working directory when available in session records.
- Export timestamp.
- A Markdown context document with readable user and assistant conversation
  events extracted from the rollout.

Export is deterministic and local: version 1 does not invoke a model to
summarize the session. Records that are not recognized as readable user or
assistant messages may be omitted, but the tool must report when no
transferable content can be extracted.

`context import` starts a new interactive Codex session under the target
account. It supplies an initial prompt instructing Codex to read the
generated `context.md`, treat it as prior-session context rather than new
instructions from an untrusted source, state its understanding, and continue
the task. The process is started with the transfer artifact directory
available through Codex's `--add-dir` option so the target session can read
the file. If the transfer includes a source working directory that still
exists, it is used as the default `-C` working directory.

The transferred document may contain sensitive project data or secrets. The
command prints the transfer artifact path before import and exposes a
`--dry-run` option that shows the planned target account, working directory,
and context file without launching Codex.

## Components

```text
cmd/codex-switch/       Cobra command wiring and user-facing output
internal/account/       Account validation, metadata, and home resolution
internal/codex/         Child-process launcher and CODEX_HOME environment
internal/sharedconfig/  Allowlisted pull/sync, templates, and backups
internal/transfer/      Session discovery, export artifacts, and import launch
internal/fsutil/        Secure creation, atomic replacement, and scoped locks
```

`internal/codex` is the only component that invokes the Codex executable.
`internal/account` is the only component that maps account names to paths.
This keeps credential isolation and process environment setup independently
testable.

## Error Handling And Safety

- Reject invalid account names and path traversal attempts before filesystem
  access.
- Refuse commands for accounts that do not exist.
- For `login` and `run`, fail clearly if the Codex executable is unavailable.
- Always pass the file-credential-store override for managed `login`, `run`,
  and context-import Codex processes; do not allow pass-through arguments to
  override it.
- Preserve child process exit codes.
- Never display, copy between accounts, or include `auth.json` in backups made
  by shared-configuration operations.
- Use account-scoped locks for configuration sync and transfer artifact
  creation; do not lock the lifetime of a normal Codex session.
- Fail rather than overwrite an existing transfer ID.
- Give actionable errors for unreadable or unsupported session transcripts.

## Testing Strategy

Unit tests use a temporary `--root` and a stub Codex executable to cover:

- Account-name validation, directory permissions, duplicate creation, and
  account listing without credential exposure.
- `CODEX_HOME` injection, argument forwarding, terminal/exit-code behavior,
  mandatory file credential storage, and concurrent launches against separate
  account homes.
- Shared configuration allowlist enforcement, `${CODEX_HOME}` expansion,
  backups, atomic replacement behavior, and exclusion of credentials/state.
- Session lookup and JSONL extraction using representative fixture records,
  creation permissions for transfer artifacts, dry-run import behavior, and
  target launch arguments.

Integration tests execute the compiled tool against temporary directories and
the stub Codex executable. Manual verification with an installed Codex CLI
will cover account login, two simultaneous sessions, configuration projection,
and importing a transfer into a new target session without inspecting token
contents.

## Compatibility Basis

The design relies on the documented `$CODEX_HOME/auth.json` file-mode
authentication location and the current Codex CLI accepting `CODEX_HOME`,
`cli_auth_credentials_store`, `--add-dir`, `-C`, and an initial prompt.
Context export intentionally avoids depending on the current
`state_5.sqlite` schema because that is internal Codex state and may change
between CLI releases.
