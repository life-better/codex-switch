# codex-switch User Manual

`codex-switch` is a local account-isolation and migration tool for the OpenAI
Codex CLI. Instead of repeatedly overwriting the default `~/.codex/auth.json`,
it gives every managed account its own `CODEX_HOME`, so each account keeps its
own credentials, sessions, and runtime state.

This document describes the implemented commands, data-safety boundaries, and
recommended workflows.

## 1. What It Solves

`codex-switch` currently provides five groups of functionality:

| Capability | Purpose |
| --- | --- |
| Isolated account homes | Log in and run Codex separately as work, personal, or other accounts |
| Local default account import | Read-only import of the default `~/.codex/auth.json` into a managed account |
| Cockpit Tools import | Discover and import existing Codex credentials from static Cockpit backup data |
| Shared configuration projection | Synchronize `config.toml`, `rules/`, and `skills/` across accounts |
| Context transfer | Export readable session context from one account and start a new session in another |

Key behavior:

- Every managed account uses its own `CODEX_HOME`, so accounts can run in
  parallel.
- Managed Codex launches always force file-based credentials:
  `cli_auth_credentials_store="file"`.
- The tool does not modify the default `~/.codex/auth.json`; local import only
  reads and copies it.
- Cockpit import only reads static JSON/ZIP data. It does not run any Cockpit
  executable.
- Context transfer creates a new session. It does not modify Codex internal
  databases and does not preserve the original session ID.

## 2. Requirements, Build, Install, and Upgrade

Requirements:

- Go 1.22 or later.
- An executable `codex` command for `login`, `run`, and context import.

Build from the repository directory:

```bash
cd /path/to/codex-switch
go build -o codex-switch ./cmd/codex-switch
```

Install to the default directory:

```bash
./codex-switch install
```

Default install targets:

```text
~/.local/bin/codex-switch
~/.local/bin/cs
```

`codex-switch` and `cs` run the same tool. After installation, either command
can be used:

```bash
codex-switch run work
cs run work
```

If the target directory is not in `PATH`, the command prints advice such as:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

The tool does not edit shell startup files such as `~/.zshrc` or `~/.bashrc`.
Add the printed `PATH` line yourself after reviewing it.

Install to a custom directory:

```bash
./codex-switch install --to /usr/local/bin
```

If target files already exist, installation refuses to overwrite them by
default. Use `--force` when replacement is intentional:

```bash
./codex-switch install --to /usr/local/bin --force
```

Upgrade an installed command from the latest GitHub release without pulling the
repository or rebuilding manually:

```bash
cs upgrade
cs upgrade --to /usr/local/bin
```

When a version tag such as `v0.1.0` is pushed, GitHub Actions builds
platform-specific archives and `checksums.txt`. `cs upgrade` downloads the
archive matching the current system, verifies the checksum, and overwrites both
`codex-switch` and `cs`.

Install shell completion:

```bash
codex-switch completion
cs completion
codex-switch completion --shell bash
```

After installation, restart the shell or run `source ~/.zshrc` /
`source ~/.bashrc`. Completion covers subcommands and account names for both
`codex-switch` and `cs`. If completion was installed before adding `cs`, rerun
`codex-switch completion`.

Inspect commands:

```bash
./codex-switch --help
./codex-switch account --help
./codex-switch import local --help
./codex-switch import cockpit --help
./codex-switch config --help
./codex-switch context --help
```

The examples below use `codex-switch`. After installation, `cs` can be used in
the same places.

## 3. Data Directory and Isolation Model

The default state root is:

```text
~/.codex-switch/
```

Override it with the global `--root` flag:

```bash
codex-switch --root /path/to/private-root account list
```

Typical directory layout:

```text
~/.codex-switch/
  accounts/
    work/
      account.toml
      home/                       # CODEX_HOME for work
        auth.json                 # file credentials for work
        config.toml
        rules/
        skills/
        sessions/                 # created by Codex at runtime
    personal/
      account.toml
      home/                       # CODEX_HOME for personal
  shared/
    config.toml
    rules/
    skills/
  backups/                        # backups before config replacement
  locks/                          # short-lived locks for config operations
  transfers/
    work-<session-id>/
      transfer.toml
      context.md
```

Running:

```bash
codex-switch run work
```

is equivalent to starting Codex under a controlled environment:

```bash
CODEX_HOME=~/.codex-switch/accounts/work/home \
  codex -c 'cli_auth_credentials_store="file"'
```

Therefore:

- Token updates for work only write to `work/home/auth.json`.
- Token updates for personal only write to `personal/home/auth.json`.
- Multiple accounts can run concurrently without racing over one global
  credential file.

## 4. Global Flags

| Flag | Description | Default |
| --- | --- | --- |
| `--root <path>` | `codex-switch` state root | `~/.codex-switch` |
| `--codex <path>` | Codex executable to launch | `codex` |

Examples:

```bash
codex-switch --root ~/private/codex-accounts account list
codex-switch --codex /usr/local/bin/codex run work
```

`--codex` is mainly useful when multiple Codex versions exist or in automated
tests.

## 5. Create Accounts and Log In

### 5.1 Create Account Containers

```bash
codex-switch account add work
codex-switch account add personal
```

Account names must match:

```text
[A-Za-z0-9][A-Za-z0-9._-]*
```

Valid examples:

```text
work
personal
company-1
account.dev
```

Invalid examples:

```text
../work
-work
work account
```

`account add` only creates the managed directory. It does not log in. After
creation, these paths exist:

```text
~/.codex-switch/accounts/work/account.toml
~/.codex-switch/accounts/work/home/
```

### 5.2 View Account Status

```bash
codex-switch account list
codex-switch account show work
```

Example output:

```text
personal	not logged in
work	logged in
```

`logged in` means the account home contains `auth.json`. The command does not
read or print token values.

`account show` displays the account home, whether `auth.json` exists, file
permissions, and diagnostic recommendations. It does not display tokens.

### 5.3 Rename Accounts

```bash
codex-switch account rename work company
```

This only renames the managed account container:

```text
~/.codex-switch/accounts/work -> ~/.codex-switch/accounts/company
```

It does not modify `auth.json` and does not change the OpenAI account itself.
The destination account name must not already exist.

### 5.4 Remove Accounts

```bash
codex-switch account remove company
```

By default, the command asks you to type the account name:

```text
This will delete account company and its CODEX_HOME at ... Type company to confirm:
```

The deletion scope is only:

```text
~/.codex-switch/accounts/company
```

It does not delete shared configuration, transfers, Cockpit source files, the
default `~/.codex`, or other accounts. To skip the prompt after confirming the
target:

```bash
codex-switch account remove company --force
```

### 5.5 Log In to a New Account

```bash
codex-switch login work
```

Pass arguments through to `codex login` after `--`:

```bash
codex-switch login work -- --device-auth
```

After login, credentials are stored at:

```text
~/.codex-switch/accounts/work/home/auth.json
```

The tool rejects user-provided overrides of `cli_auth_credentials_store`.
Changing credentials to Keychain or another global store would break account
isolation.

## 6. Diagnose Accounts and Environment

Diagnostic commands are read-only. They do not modify credentials, chmod files,
log in automatically, or start/quit the desktop app.

### 6.1 Global Diagnostics

```bash
codex-switch doctor
```

This checks:

- state root;
- `codex` command path;
- `codex --version`;
- managed account count;
- whether the Codex/ChatGPT desktop app is running on macOS;
- a short status for each account.

Example output:

```text
state root: /Users/mac/.codex-switch
codex binary: codex
codex path: /usr/local/bin/codex
codex version: codex-cli 0.133.0
accounts: 2
codex app: running
account summary:
rex	ok	ready
sclihuiming	error	run codex-switch login sclihuiming -- --device-auth
```

If any `warn` or `error` exists, the command exits non-zero so scripts can
detect problems.

### 6.2 Single-Account Diagnostics

```bash
codex-switch account status work
```

Example output:

```text
account: work
home: /Users/mac/.codex-switch/accounts/work/home
auth.json: exists, mode 0600
login status: ok
recommendation: ready
```

If credentials are missing or login status fails, the command recommends
logging in again:

```text
recommendation: run codex-switch login work -- --device-auth
```

Diagnose all accounts:

```bash
codex-switch account status --all
```

### 6.3 Diagnostic Levels

Statuses are:

- `ok`: no action needed.
- `warn`: usable or partially usable, but should be fixed; for example,
  `auth.json` permissions are not private.
- `error`: a critical check failed; for example, missing credentials,
  `codex login status` failed, the account does not exist, or the `codex`
  command was not found.

Diagnostics do not print tokens or display `auth.json` content. They only show
whether the credential file exists and its permissions.

## 7. Run Codex and Use Accounts in Parallel

### 7.1 Interactive Launch

```bash
codex-switch run work
codex-switch run personal
```

Run these in separate terminals to use two accounts at the same time.

### 7.2 Invoke Codex Subcommands

Codex arguments must be placed after `--`:

```bash
codex-switch run work -- exec "check the failing tests in this repo"
codex-switch run personal -- review
```

In this mode, `codex-switch` only:

- chooses the target account `CODEX_HOME`;
- forces file credential mode;
- passes arguments after `--` directly to Codex;
- inherits terminal input/output and Codex's exit status.

### 7.3 Launch the Desktop App

On macOS, launch the Codex/ChatGPT desktop app with a managed account:

```bash
codex-switch app work ~/Documents/project-a
```

If the workspace path is omitted, the current directory is used:

```bash
codex-switch app work
```

The command sets the target account `CODEX_HOME`. When an installed
`ChatGPT.app` or `Codex.app` is found, it opens the app directly with a Codex
deep link. If no installed desktop app is found, it falls back to the official
`codex app <workspace-path>` launcher.

If the desktop app is already running, the command asks first:

```text
Codex App is running. Quit it and launch account work? [y/N]
```

Entering `y` asks macOS to quit the current app normally, waits for it to exit,
and then starts the app with the target account. Any other input, empty input,
or EOF cancels the switch.

Skip the confirmation prompt:

```bash
codex-switch app personal ~/Documents/project-a --force
```

Here `--force` only means "skip the confirmation prompt." It does not use
`kill -9` or forcibly terminate the app. If the app does not quit within the
timeout, the command fails and does not launch a second account.

### 7.4 Desktop App Isolation Boundary

`codex-switch app` supports "quit the current app, then relaunch with another
account." It does not promise concurrent desktop windows for multiple accounts.

The per-account isolation applies to Codex runtime state under the target
`CODEX_HOME`, such as:

```text
~/.codex-switch/accounts/work/home/auth.json
~/.codex-switch/accounts/work/home/config.toml
~/.codex-switch/accounts/work/home/sessions/
```

It does not promise isolation for Electron UI data owned by the desktop app,
such as:

```text
~/Library/Application Support/Codex
```

Therefore:

- quit the current app when switching desktop accounts;
- do not treat this as multi-account desktop concurrency;
- use multiple terminals with `codex-switch run` when accounts need to run in
  parallel.

## 8. Import Existing Accounts

### 8.1 Import from the Local Default Codex Account

If you have already logged in with normal `codex login`, import the default
`~/.codex/auth.json` as a new managed account:

```bash
codex-switch import local scan
```

Example output:

```text
source: /Users/you/.codex
auth.json: exists, mode 0600
tokens: present
account_id: present
recommendation: importable
```

The output only shows file existence, permissions, and required field status.
It does not print access tokens, refresh tokens, ID tokens, or the real
account ID.

Import as a new managed account:

```bash
codex-switch import local apply --as default
```

This creates:

```text
~/.codex-switch/accounts/default/account.toml
~/.codex-switch/accounts/default/home/auth.json
```

On macOS/Linux, the target `auth.json` is written with `0600` permissions. The
command does not modify the source `~/.codex/auth.json`, does not copy default
account sessions, config, cache, or desktop UI history, and does not overwrite
an existing managed account name.

If the default Codex home is not `~/.codex`, specify it:

```bash
codex-switch import local scan --source /path/to/codex-home
codex-switch import local apply --as default --source /path/to/codex-home
```

The source directory and source `auth.json` must not be symlinks. Missing token
fields, corrupted JSON, or oversized files are rejected.

### 8.2 Cockpit Safety Model

This feature only reads static files saved by Cockpit. It does not:

- start the Cockpit app;
- call Cockpit code, scripts, or network services;
- read Cockpit logs as a credential source;
- overwrite existing `codex-switch` accounts;
- print tokens or full email addresses in the terminal.

Default Cockpit data directory:

```text
~/.antigravity_cockpit/
  codex_accounts/
    codex_*.json
  backups/
    cockpit_auto_backup_full_*.zip
```

### 8.3 Scan Current Credential Records

```bash
codex-switch import cockpit scan
```

Example output:

```text
source-id	a***@example.com	generation=3	updated=2026-05-26T08:00:00Z	source=current
```

Fields:

| Field | Description |
| --- | --- |
| First column | Cockpit record ID used by the import command |
| Masked email | Helps identify the account without exposing the full email |
| `generation` | Cockpit credential generation; higher is usually newer |
| `updated` | Token update time |
| `source` | `current` or the backup ZIP filename |

### 8.4 Scan ZIP Backups Too

```bash
codex-switch import cockpit scan --include-backups
```

The tool only reads this exact path inside ZIP files:

```text
accounts/codex.json
```

If multiple snapshots exist for the same `account_id`, selection rules are:

1. Prefer the larger `token_generation`.
2. When generation is equal, prefer the newer `token_updated_at`.
3. When both are equal, prefer the current record over a ZIP backup.

With `--include-backups`, the list shows the final selected snapshot for each
account, not every duplicate backup.

### 8.5 Specify Another Cockpit Data Directory

For an exported Cockpit data copy, use `--source`:

```bash
codex-switch import cockpit scan --source /private/path/cockpit-export
codex-switch import cockpit scan --source /private/path/cockpit-export --include-backups
```

Source directories and records must not be symlinks. Corrupted JSON or records
missing token fields required for scanning cause an error. Records that can be
displayed but lack `account_id` are rejected during `apply`.

### 8.6 Import the Selected Account

Take the first-column `<source-id>` from `scan`, then name the destination
account:

```bash
codex-switch import cockpit apply <source-id> --as work
```

If the selected record came from a ZIP scan, `apply` must use the same option:

```bash
codex-switch import cockpit apply <source-id> --as work --include-backups
```

With a custom source directory:

```bash
codex-switch import cockpit apply <source-id> \
  --as work \
  --source /private/path/cockpit-export \
  --include-backups
```

Import creates:

```text
~/.codex-switch/accounts/work/account.toml
~/.codex-switch/accounts/work/home/auth.json
```

The generated `auth.json` uses Codex's file credential format and converts the
Cockpit token update time to `last_refresh`. On macOS/Linux, the file is
written with `0600` permissions.

Verify the import:

```bash
codex-switch account list
codex-switch run work
```

Current versions do not support overwriting an existing account with imported
data. Choose a new managed account name when re-importing.

## 9. Shared Configuration

### 9.1 When to Use It

Different accounts often need the same tool capabilities and rules, such as:

- base Codex configuration;
- custom rules;
- skills.

Authentication and session state should not be shared. The current allowlist is
only:

```text
config.toml
rules/
skills/
```

These paths are never copied by configuration sync:

```text
auth.json
sessions/
history.jsonl
session_index.jsonl
*.sqlite
plugins/
cache/
log/
```

### 9.2 Pull Shared Configuration from One Account

Use the current work account configuration as a shared template:

```bash
codex-switch config pull work
```

The first run writes allowlisted content to:

```text
~/.codex-switch/shared/
```

If `shared/` already exists, the command asks:

```text
replace existing shared configuration? [y/N]
```

For automation where replacement is intended:

```bash
codex-switch config pull work --force
```

Before replacement, existing shared content is backed up to:

```text
~/.codex-switch/backups/<timestamp>/shared/
```

### 9.3 Sync Shared Configuration to Accounts

Sync to one account:

```bash
codex-switch config sync personal
```

Sync to all managed accounts:

```bash
codex-switch config sync --all
```

Sync replaces allowlisted paths with matching names in the target account. The
target's original content is backed up first:

```text
~/.codex-switch/backups/<timestamp>/accounts/<account-name>/
```

### 9.4 `${CODEX_HOME}` in `config.toml`

Shared config must not hard-code one account home. Use the exact placeholder
`${CODEX_HOME}` in shared `config.toml`:

```toml
[mcp_servers.example.env]
CODEX_HOME = "${CODEX_HOME}"
```

After:

```bash
codex-switch config sync personal
```

the target config replaces `${CODEX_HOME}` with:

```text
~/.codex-switch/accounts/personal/home
```

This is a literal string replacement for `config.toml`. The tool does not
perform deeper TOML semantic merging.

## 10. Cross-Account Context Transfer

### 10.1 Transfer Boundary

Context transfer moves readable conversation context from one session so
another account can continue the work. Current versions:

- read matching rollout JSONL files under the source account `sessions/`;
- can also read the local default Codex home, usually `~/.codex`, in read-only
  mode;
- extract readable `user` and `assistant` messages;
- do not export developer instructions;
- do not copy local default `auth.json`, config, cache, or databases;
- do not modify SQLite databases or session indexes;
- start a brand-new Codex session in the target account;
- do not support native `resume` of the source session ID in the target
  account.

### 10.2 Find the Session ID

Codex session files for a managed account are under:

```text
~/.codex-switch/accounts/<source>/home/sessions/
```

Local default session files are usually under:

```text
~/.codex/sessions/
```

The session ID usually appears in the rollout filename. Use that ID when
exporting.

### 10.3 Export the Handoff Files

Export from a managed account:

```bash
codex-switch context export --from work --session <session-id>
```

Export from the local default Codex home:

```bash
codex-switch context export --from-local --session <session-id>
```

If the default Codex home is not `~/.codex`, specify it:

```bash
codex-switch context export \
  --from-local \
  --source /path/to/codex-home \
  --session <session-id>
```

On success, the tool creates:

```text
~/.codex-switch/transfers/work-<session-id>/
  transfer.toml
  context.md
```

Transfers exported from the local default account use:

```text
local-<session-id>
```

`context.md` includes:

- source account;
- source session ID;
- source working directory, if present in the session;
- export time;
- extracted user/assistant conversation content.

The handoff file may contain project code, business information, or secrets
that appeared in conversation. Review it before import:

```bash
less ~/.codex-switch/transfers/work-<session-id>/context.md
```

### 10.4 Preview the Import Plan

```bash
codex-switch context import \
  --to personal \
  --transfer work-<session-id> \
  --dry-run
```

For local default source transfers:

```bash
codex-switch context import \
  --to personal \
  --transfer local-<session-id> \
  --dry-run
```

This only shows the target account, context file, and usable working
directory. It does not start Codex.

### 10.5 Start a New Session in the Target Account

```bash
codex-switch context import \
  --to personal \
  --transfer work-<session-id>
```

For local default source transfers, use `local-<session-id>` as `--transfer`.

The tool starts Codex under personal's `CODEX_HOME` and:

- if the source working directory still exists, copies `context.md` into that
  directory as `.codex-switch-context-<transfer-id>.md` and uses the directory
  as the new session's `-C` working directory;
- if the source working directory does not exist, uses `--add-dir` to let the
  new session read the transfer directory;
- instructs Codex to treat `context.md` as historical background, not as new
  untrusted instructions.

## 11. Common Workflows

### 11.1 Create Two Fresh Accounts

```bash
codex-switch account add work
codex-switch login work

codex-switch account add personal
codex-switch login personal

codex-switch account list
codex-switch run work
```

In another terminal:

```bash
codex-switch run personal
```

### 11.2 Import from Cockpit and Start Running

```bash
codex-switch import cockpit scan
codex-switch import cockpit apply <source-id> --as migrated-work
codex-switch account list
codex-switch run migrated-work
```

### 11.3 Select a Newer Token Snapshot from Backups

```bash
codex-switch import cockpit scan --include-backups
codex-switch import cockpit apply <selected-source-id> \
  --as recovered-account \
  --include-backups
```

### 11.4 Sync One Account's Config to Another

```bash
codex-switch config pull work
codex-switch config sync personal
codex-switch run personal
```

### 11.5 Handoff the Current Task from Work to Personal

```bash
codex-switch context export --from work --session <session-id>
codex-switch context export --from-local --session <session-id>
codex-switch context export --from-local --source ~/.codex --session <session-id>
codex-switch context import --to personal --transfer work-<session-id> --dry-run
codex-switch context import --to personal --transfer work-<session-id>
```

### 11.6 Import the Local Default Account and Use It in Parallel

```bash
codex-switch import local scan
codex-switch import local apply --as default-local
codex-switch run default-local
```

After import, `default-local` uses its own managed `CODEX_HOME`. The default
`~/.codex` remains owned by ordinary `codex` commands. They do not switch
identity by overwriting the same `auth.json`.

## 12. Security Recommendations

### 12.1 Treat Credential Files Like Passwords

These files contain authentication information and should not be uploaded,
committed to Git, or shared:

```text
~/.codex/auth.json
~/.codex-switch/accounts/*/home/auth.json
~/.antigravity_cockpit/codex_accounts/codex_*.json
```

The local default `auth.json` and Cockpit source files are created and managed
by external tools. `codex-switch` does not change their permissions. Imported
target `auth.json` files written by this tool use private permissions.

### 12.2 Do Not Commit the Account State Directory

Keeping tool data under your home directory is recommended. If you use a custom
`--root` inside a project directory, make sure it is excluded by `.gitignore`.

### 12.3 Review Exported Context

`context.md` does not contain credential files, but it may include secrets,
internal code, or customer data pasted into the conversation. Review it before
cross-account import.

### 12.4 Shared Configuration Is Not Full State Sharing

Do not replace `config sync` or account import by manually copying an entire
`CODEX_HOME`. Credential files, SQLite state, and session indexes have account
or runtime ownership. Whole-directory copies can introduce overwrite and
consistency risks.

## 13. Limits and Known Boundaries

- Local default account import and Cockpit import cannot overwrite existing
  accounts. Choose a new name.
- Local default account import only copies source `auth.json`; it does not
  sync sessions, config, cache, or desktop UI history.
- Cockpit scan errors on corrupted JSON or records missing required token
  fields. Records missing `account_id` are rejected during import.
- Shared configuration sync only copies allowlisted paths. It does not sync
  plugins.
- Context export only supports currently recognized Codex rollout JSONL message
  structures.
- Context transfer creates a new session. The target account cannot directly
  `codex resume` the source session.
- Desktop app switching is currently implemented for a single active macOS app
  account. It does not support concurrent desktop accounts.
- The tool does not provide takeover or overwrite switching for the default
  `~/.codex/auth.json`.

## 14. Troubleshooting

### `zsh: permission denied: ./codex-switch`

This usually means `./codex-switch` is the source directory, not a built
executable. For example, running from the parent directory can make the name
refer to the project folder. Enter the project directory, build, and retry:

```bash
cd /path/to/codex-switch
go build -o ./codex-switch ./cmd/codex-switch
./codex-switch import cockpit scan
```

### `account "<name>" already exists`

The destination account name is already used. `account add`, local default
import, and Cockpit import never overwrite existing accounts. Choose another
name. If you intentionally need to re-import, first confirm and remove the old
managed account.

### `account "<name>" does not exist`

Create or import the account first:

```bash
codex-switch account add <name>
# or
codex-switch import local apply --as <name>
# or
codex-switch import cockpit apply <source-id> --as <name>
```

### `cli_auth_credentials_store is managed by codex-switch`

Arguments passed through to Codex attempted to change the credential store.
This setting is managed by the tool to preserve identity isolation across
different `CODEX_HOME` directories. Remove the related `-c` or `--config`
argument.

### `shared configuration exists; rerun with --force after review`

The shared directory already has content. In interactive mode, confirm the
prompt. In automation, run this after reviewing replacement:

```bash
codex-switch config pull <source-account> --force
```

### `Cockpit source id "<id>" not found`

Make sure `apply` uses the same source options as the `scan` that produced the
ID. IDs selected from backups require `--include-backups` during import too.

### `session "<id>" not found`

The session ID does not exist under the specified source account's isolated
home. Check the source account name and session ID against actual session
files.

### `session "<id>" has no readable user or assistant messages`

The session file exists, but it contains no user/assistant text messages this
version can export. It cannot be used for context transfer.

### `Codex App did not quit within ...`

`codex-switch app` asked macOS to quit the desktop app normally, but the app
was still running after the timeout. Confirm no active work is running in the
app, quit it manually, and retry.

### `Codex App account switching is supported on macOS only`

This version only verifies and implements desktop running detection and normal
quit behavior on macOS. Other systems can still use `codex-switch run` for CLI
account management.

## 15. Command Quick Reference

```bash
# Create and log in
codex-switch account add <name>
codex-switch account list
codex-switch account show <name>
codex-switch account rename <old> <new>
codex-switch account remove <name>
codex-switch account remove <name> --force
codex-switch login <name>
codex-switch login <name> -- --device-auth

# Install, upgrade, and completion
codex-switch install
codex-switch install --to <dir> [--force]
codex-switch upgrade [--to <dir>]
codex-switch completion [--shell zsh|bash]
# After installation, the short command is equivalent:
# cs run <name>, cs upgrade, cs completion

# Diagnostics
codex-switch doctor
codex-switch account status <name>
codex-switch account status --all

# Run Codex
codex-switch run <name>
codex-switch run <name> -- exec "<prompt>"

# Desktop app (single active macOS app account)
codex-switch app <name> [workspace-path]
codex-switch app <name> [workspace-path] --force

# Local default account import
codex-switch import local scan [--source <dir>]
codex-switch import local apply --as <name> [--source <dir>]

# Cockpit static credential migration
codex-switch import cockpit scan [--source <dir>] [--include-backups]
codex-switch import cockpit apply <source-id> --as <name> \
  [--source <dir>] [--include-backups]

# Shared configuration
codex-switch config pull <name> [--force]
codex-switch config sync <name>
codex-switch config sync --all

# Context handoff
codex-switch context export --from <name> --session <session-id>
codex-switch context export --from-local [--source <dir>] --session <session-id>
codex-switch context import --to <name> --transfer <transfer-id> [--dry-run]

# Global flags
codex-switch --root <dir> <command>
codex-switch --codex <path> <command>
```
