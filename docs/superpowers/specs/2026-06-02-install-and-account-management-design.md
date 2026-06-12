# Install And Account Management Design

**Date:** 2026-06-02
**Status:** Approved
**Extends:** `2026-05-26-codex-switch-design.md`

## Goal

Make `codex-switch` easier to use after building by adding a self-install
command and basic managed-account lifecycle operations.

## Confirmed Scope

- Add `codex-switch install [--to <dir>] [--force]`.
- Keep Cobra's existing `completion` command available for shell completion.
- Add `codex-switch account show <name>`.
- Add `codex-switch account rename <old> <new>`.
- Add `codex-switch account remove <name> [--force]`.
- Never print token values or `auth.json` contents.
- Do not edit shell startup files such as `~/.zshrc`.
- Do not install completion files automatically.
- Do not add backup/restore semantics in version 1.

## Install Command

```bash
codex-switch install
codex-switch install --to ~/.local/bin
codex-switch install --to /usr/local/bin
codex-switch install --force
```

Default target directory:

```text
~/.local/bin
```

The command copies the currently running executable to:

```text
<target-dir>/codex-switch
```

Behavior:

- Create the target directory if it does not exist.
- Write the installed binary with executable permissions (`0755` on
  Unix-like systems).
- Refuse to overwrite an existing target unless `--force` is set.
- Refuse targets that exist but are not regular files.
- After installation, check whether the target directory is present in
  `PATH`.
- If the target directory is missing from `PATH`, print an explicit zsh/bash
  friendly suggestion, for example:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

The command must not modify shell rc files automatically because doing so can
create duplicate lines, affect unrelated shells, or surprise users.

## Shell Completion

`codex-switch completion` auto-detects the user's shell from `$SHELL` and
installs the completion script permanently:

- **zsh**: writes to `~/.zsh/completions/_codex-switch`, adds `fpath` to
  `~/.zshrc` if needed.
- **bash**: writes to
  `~/.local/share/bash-completion/completions/codex-switch`, sources it
  from `~/.bashrc` if needed.

When stdout is not a terminal (e.g. piped), the command outputs the raw
script instead of installing.

All commands that accept account names (`login`, `run`, `app`, `account
show/rename/remove/status`, `config pull/sync`) register dynamic
`ValidArgsFunction` so that tab completion suggests existing account names.

## Account Show

```bash
codex-switch account show <name>
```

Output includes:

- account name;
- account home path;
- whether `auth.json` exists;
- `auth.json` mode when it exists;
- current diagnostic recommendation from the existing lightweight account
  status checker.

This can reuse the same report formatter used by `account status <name>`.

## Account Rename

```bash
codex-switch account rename <old> <new>
```

Behavior:

- Validate both account names with the existing account-name rules.
- Refuse when the source account does not exist.
- Refuse when the target account already exists.
- Rename only the managed account directory:

```text
~/.codex-switch/accounts/<old> -> ~/.codex-switch/accounts/<new>
```

- Update `account.toml` so the stored name matches the new account name.
- Do not modify `home/auth.json`, sessions, config, or runtime state.

The rename is an account container operation. It does not alter OpenAI
account identity.

## Account Remove

```bash
codex-switch account remove <name>
codex-switch account remove <name> --force
```

Behavior:

- Refuse when the account does not exist.
- Default mode asks for a typed confirmation:

```text
This will delete account rex and its CODEX_HOME. Type rex to confirm:
```

- Any answer other than the exact account name cancels the removal.
- `--force` skips confirmation.
- Remove only:

```text
~/.codex-switch/accounts/<name>
```

- Do not touch shared config, transfers, Cockpit source files, default
  `~/.codex`, or other accounts.

The command may print a warning if Codex App is currently running, but it
must not quit the App automatically.

## Components

```text
internal/install/     self-install copy logic, PATH detection, permissions
internal/account/     show/rename/remove account store operations
internal/cli/         command wiring, confirmation prompts, output
README.md             install and lifecycle quick examples
docs/USAGE.zh-CN.md   detailed usage, PATH and deletion warnings
```

`internal/install` should accept injected executable path and environment in
tests. `internal/account` owns directory operations so CLI stays thin.

## Safety And Privacy

- Do not print tokens or credential JSON.
- Do not edit shell startup files.
- Do not overwrite installed binaries without `--force`.
- Do not delete accounts without exact typed confirmation or `--force`.
- Do not delete unrelated directories, shared config, transfers, or Cockpit
  files.
- Do not follow account paths outside the managed `accounts` root.

## Testing

Unit tests cover:

- install creates missing target directory and copies bytes with executable
  permissions;
- install refuses existing target without `--force`;
- install reports PATH-present versus PATH-missing advice;
- account rename validates names, refuses existing targets, updates
  `account.toml`, and preserves home contents;
- account remove requires exact typed confirmation in CLI tests;
- `--force` removes without prompting;
- account show/status output never includes token material;
- no operation touches shared config or transfers.

Manual verification after automated tests:

```bash
codex-switch install --to /private/tmp/codex-switch-install-test --force
/private/tmp/codex-switch-install-test/codex-switch --help
codex-switch account show rex
```
