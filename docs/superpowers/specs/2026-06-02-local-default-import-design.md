# Local Default Codex Import Design

**Date:** 2026-06-02
**Status:** Approved
**Extends:** `2026-05-26-codex-switch-design.md`

## Goal

Add a safe local import source that copies the user's existing default Codex
file credentials from `~/.codex/auth.json` into a newly named managed
`codex-switch` account.

## Confirmed Scope

- Add `codex-switch import local scan [--source <dir>]`.
- Add `codex-switch import local apply --as <name> [--source <dir>]`.
- Default `--source` to `~/.codex`.
- Read only `<source>/auth.json`.
- Validate that the auth file has the current Codex file-auth shape.
- Print only a safe summary: source path, auth presence, mode, token fields
  present/missing, and recommendation.
- Import into a new managed account and write target `auth.json` with mode
  `0600`.
- Refuse to overwrite an existing managed account.
- Do not modify the source `~/.codex` directory or source `auth.json`.

## Non-Goals

- Do not move or delete `~/.codex/auth.json`.
- Do not chmod the source auth file.
- Do not import sessions, SQLite, caches, logs, App UI history, or plugin
  runtime files.
- Do not import `config.toml`; users can use existing `config pull/sync`
  workflows if they want shared configuration.
- Do not parse or print token values.

## CLI Surface

```bash
codex-switch import local scan [--source <dir>]
codex-switch import local apply --as <name> [--source <dir>]
```

Examples:

```bash
codex-switch import local scan
codex-switch import local apply --as default
codex-switch import local scan --source ~/.codex
codex-switch import local apply --source ~/.codex --as default
```

## Source Format

The expected source file is:

```text
<source>/auth.json
```

The current observed Codex file-auth shape is:

```json
{
  "OPENAI_API_KEY": null,
  "tokens": {
    "id_token": "...",
    "access_token": "...",
    "refresh_token": "...",
    "account_id": "..."
  },
  "last_refresh": "..."
}
```

The importer must allow `OPENAI_API_KEY` to exist with any JSON value but must
require:

- `tokens.id_token`
- `tokens.access_token`
- `tokens.refresh_token`
- `tokens.account_id`

`last_refresh` should be preserved if present but is not a required field for
import.

## Scan Output

`scan` should never print tokens or raw JSON. Example:

```text
source: /Users/mac/.codex
auth.json: exists, mode 0644
tokens: present
account_id: present
recommendation: importable, but source auth.json is not private
```

If the file is missing or malformed, print a concise diagnosis and return a
non-zero exit code.

## Apply Behavior

`apply --as <name>`:

1. Validates the source auth file.
2. Creates the target account through `account.Store.Create`.
3. Writes the source auth JSON into:

```text
~/.codex-switch/accounts/<name>/home/auth.json
```

with mode `0600` using atomic write mechanics.

If account creation succeeds but writing auth fails, remove only the
just-created managed account directory, matching the Cockpit import cleanup
pattern.

## Components

```text
internal/localimport/   Read-only auth scan, validation, safe summary, import
internal/cli/           `import local scan/apply` command wiring
README.md              Short local default import examples
docs/USAGE.zh-CN.md    Detailed Chinese local import guidance
```

`internal/localimport` can depend on `internal/account` and `internal/fsutil`.
It must not call Codex or access Cockpit files.

## Safety And Privacy

- Refuse symbolic-link source directories and symbolic-link `auth.json`
  files.
- Refuse non-regular auth files.
- Limit auth file reads to the existing Cockpit max record size pattern
  (`8 MiB` is enough).
- Never print token strings, raw JSON, or full auth contents.
- Preserve target private permissions.
- Do not mutate source permissions even when source mode is too broad.

## Testing

Unit tests cover:

- scan of valid auth and safe output summary fields;
- refusal of missing, malformed, symlink, and incomplete auth files;
- warning/recommendation for source mode with group/other bits;
- import creates a new managed account and target `auth.json` mode `0600`;
- import refuses existing target account;
- import output never contains token values.

CLI tests cover:

- `import local scan` default/source flag behavior;
- `import local apply --as <name>`;
- `--as` required;
- no token leakage to stdout/stderr.

Manual verification:

```bash
codex-switch import local scan
codex-switch import local apply --as default-local
codex-switch account status default-local
```
