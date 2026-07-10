# codex-switch

`codex-switch` runs each Codex account with its own `CODEX_HOME`, allowing
separate accounts to be used concurrently without replacing the default
`~/.codex/auth.json`.

Detailed guide: [English](docs/USAGE.md) | [中文](docs/USAGE.zh-CN.md)

## Build

Build and run from the repository directory. If the shell is in its parent
directory, `./codex-switch` refers to this directory rather than the binary.

```bash
cd /path/to/codex-switch
go build -o ./codex-switch ./cmd/codex-switch
```

Install it into a bin directory:

```bash
./codex-switch install
./codex-switch install --to /usr/local/bin --force
```

The default install targets are `~/.local/bin/codex-switch` and the short
alias `~/.local/bin/cs`. Both commands run the same tool. The command does
not edit shell startup files; if the target directory is not in `PATH`, it
prints the `export PATH=...` line to add manually.

After installation, either command works:

```bash
codex-switch run work
cs run work
```

Upgrade an installed command from the latest GitHub release:

```bash
cs upgrade
cs upgrade --to /usr/local/bin
```

Releases are published from version tags such as `v0.1.0`; the release
workflow uploads platform-specific archives and `checksums.txt`.

Install shell completion (auto-detects your shell, installs permanently):

```bash
codex-switch completion
cs completion
codex-switch completion --shell bash
```

After installation, restart your shell or `source ~/.zshrc` / `source ~/.bashrc`.
Tab completion covers all subcommands and account names for both
`codex-switch` and `cs`. If completion was installed before adding `cs`, rerun
`codex-switch completion`.

## Accounts

```bash
./codex-switch account add work
./codex-switch account show work
./codex-switch account rename work company
./codex-switch account remove company
./codex-switch login work
./codex-switch run work
./codex-switch run work -- exec "review this repository"
```

Managed launches force Codex to use file-based credentials inside that
account's private home. Authentication is not shared across accounts.
`account remove` deletes that managed account's `CODEX_HOME` after exact
typed confirmation, or immediately with `--force`.

The default state root is `~/.codex-switch`; use `--root <path>` to override
it. Credentials and transfer artifacts are created with private permissions
on Unix-like systems.

## Diagnostics

Run lightweight, read-only checks before launching a session:

```bash
./codex-switch doctor
./codex-switch account status work
./codex-switch account status --all
```

Diagnostics inspect the Codex binary, Codex version, managed account homes,
`auth.json` existence and permissions, account-scoped `codex login status`,
and Codex App running state. They do not modify credentials or fix
permissions automatically; non-OK results return exit code 1 and print a
recommendation such as re-running device login.

## Desktop App

On macOS, launch Codex Desktop with one managed account:

```bash
./codex-switch app work ~/Documents/project-a
./codex-switch app personal ~/Documents/project-a --force
```

If Codex App is already running, the command asks before quitting it and
relaunching with the selected account. `--force` skips that prompt, but still
requests a normal App quit and stops if the App does not exit. This feature
supports one active desktop App account at a time; CLI accounts can still run
concurrently with `codex-switch run`.

## Import Local Default Account

Import the credentials from the default Codex home into a managed account:

```bash
./codex-switch import local scan
./codex-switch import local apply --as default
./codex-switch import local scan --source ~/.codex
```

The command reads only `auth.json` from the source Codex home, defaults to
`~/.codex`, and never prints token values. Import creates a new managed
account and writes the copied `auth.json` with `0600` permissions. It does
not mutate the source `~/.codex/auth.json`, copy sessions, or overwrite an
existing managed account.

## Import From Cockpit Tools

Discover Codex accounts previously saved by Cockpit Tools without running
Cockpit or trusting its executable:

```bash
./codex-switch import cockpit scan
./codex-switch import cockpit scan --include-backups
./codex-switch import cockpit apply <source-id> --as work
```

By default, scanning reads detailed records in
`~/.antigravity_cockpit/codex_accounts/`. The optional backup scan reads only
`accounts/codex.json` inside Cockpit full-backup ZIP files. List output masks
email addresses and never prints tokens. Import creates a new managed account
and writes its converted `auth.json` with private permissions; existing
managed accounts are not overwritten.

## Shared Configuration

Only `config.toml`, `rules/`, and `skills/` are eligible for sharing:

```bash
./codex-switch config pull work
./codex-switch config sync personal
./codex-switch config sync --all
```

Use `${CODEX_HOME}` in shared `config.toml`; it is replaced with each target
account home's absolute path during sync. The tool does not copy
`auth.json`, sessions, SQLite state, caches, logs, or plugin runtime data.

## Context Transfer

Export a readable conversation artifact from one account and start a new
session under another:

```bash
./codex-switch context export --from work --session <session-id>
./codex-switch context export --from-local --session <session-id>
./codex-switch context export --from-local --source ~/.codex --session <session-id>
./codex-switch context import --to personal --transfer <transfer-id> --dry-run
./codex-switch context import --to personal --transfer <transfer-id>
```

Exported Markdown may include sensitive project conversation content. Review
the context file before importing it into another account. Imports do not
edit Codex session indexes or SQLite databases and do not preserve the source
session ID. `--from-local` reads only the default local Codex home's
`sessions/` directory, defaulting to `~/.codex`; it does not import or copy
local credentials. When the source working directory still exists, import
copies the context into that workspace as `.codex-switch-context-<transfer-id>.md`
before launching Codex, avoiding an extra `--add-dir` permission requirement.
