# Doctor And Account Status Design

**Date:** 2026-06-02
**Status:** Approved
**Extends:** `2026-05-26-codex-switch-design.md`

## Goal

Add lightweight read-only diagnostics to `codex-switch` so users can quickly
see whether Codex, managed account homes, credentials, and Codex Desktop App
state look usable before launching a CLI or desktop session.

## Confirmed Scope

- Add a global `codex-switch doctor` command.
- Add `codex-switch account status <name>` and
  `codex-switch account status --all`.
- Keep diagnostics lightweight and mostly local.
- Run `codex --version` and account-scoped `codex login status`.
- Inspect account home paths and `auth.json` existence/permissions.
- Report whether Codex App is running on macOS using the existing App
  controller.
- Print actionable recommendations such as re-running device login.
- Do not modify files, permissions, credentials, sessions, or App state.
- Do not call `codex doctor` in version 1; it is intentionally heavier and
  can involve slower network/proxy checks.

## CLI Surface

```bash
codex-switch doctor
codex-switch account status <name>
codex-switch account status --all
```

`doctor` reports global state and then a compact account summary for every
managed account. `account status <name>` reports one account in more detail.
`account status --all` reports the detailed account section for all managed
accounts.

## Global Diagnostics

`doctor` prints:

- configured state root;
- configured Codex binary path or command name;
- resolved Codex binary path when it can be found on `PATH`;
- `codex --version` output when available;
- managed account count;
- Codex Desktop App running state when supported by the platform controller.

The command should not fail hard merely because one diagnostic check fails.
It should report the failed check and continue where possible, returning a
non-zero exit code only when the diagnosis finds one or more warnings/errors.

## Account Diagnostics

For each target account, status prints:

- account name;
- account home path;
- whether `auth.json` exists;
- `auth.json` mode on Unix-like systems when it exists;
- whether the mode is private enough (`0600` expected, no group/other bits);
- result of `codex login status` under that account's `CODEX_HOME` with
  `cli_auth_credentials_store="file"`;
- a recommendation.

Example successful shape:

```text
account: rex
home: /Users/mac/.codex-switch/accounts/rex/home
auth.json: exists, mode 0600
login status: ok
recommendation: ready
```

Example degraded shape:

```text
account: rex
home: /Users/mac/.codex-switch/accounts/rex/home
auth.json: exists, mode 0644
login status: failed
recommendation: run codex-switch login rex -- --device-auth
```

`account status` must never print token values or the contents of
`auth.json`. It can mention the path and mode only.

## Login Status Execution

Use the existing managed Codex launch environment:

```bash
CODEX_HOME=<account-home> \
codex login status -c 'cli_auth_credentials_store="file"'
```

The diagnostic runner captures stdout/stderr for classification. The normal
human output may summarize the result as `ok` or `failed`; it should avoid
dumping large command output by default. If the output includes helpful
non-secret text, a short single-line detail may be shown.

Version 1 does not parse Codex's status format deeply because the output can
change across Codex CLI releases. Exit code is the source of truth.

## Status Levels And Exit Codes

Use three status levels internally:

- `ok`: no action needed.
- `warn`: usable or partially usable, but there is a recommended action
  (for example insecure `auth.json` mode).
- `error`: a required check failed (for example missing account, missing
  auth, `codex login status` failure, missing Codex binary).

Exit behavior:

- return `0` only when all checks are `ok`;
- return `1` when any check is `warn` or `error`.

This makes the commands useful both interactively and in scripts.

## Components

```text
internal/diagnostic/  Global and account diagnostic checks, command runner,
                      status level aggregation, and formatted report data.
internal/codex/       Add captured `Version` and `LoginStatus` helpers using
                      the existing managed environment.
internal/cli/         Wire `doctor` and `account status`, output formatting,
                      --all validation, and exit behavior.
README.md             Short examples.
docs/USAGE.zh-CN.md   Detailed Chinese usage and troubleshooting.
```

`internal/diagnostic` should depend on `internal/account`, `internal/app`,
and `internal/codex`. It must not write account files. `internal/cli` should
own only argument parsing and report printing.

## Safety And Privacy

- Never print token values, JSON credential contents, full auth records, or
  command environment variables.
- Do not chmod `auth.json`; only recommend the fix.
- Do not run `codex login` automatically.
- Do not quit or launch Codex App.
- Keep Cockpit source files out of the diagnostic path in version 1.

## Testing

Unit tests cover:

- account status with missing auth, private auth, and insecure auth mode;
- `codex login status` success and failure classification;
- no token material appears in output;
- `doctor` continues when one account fails;
- exit code aggregation for all-ok versus warn/error reports;
- app running state is reported from an injected controller;
- CLI argument validation for `<name>` versus `--all`.

Manual verification after automated tests:

```bash
codex-switch doctor
codex-switch account status rex
codex-switch account status --all
```
