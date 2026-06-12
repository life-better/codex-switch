# Cockpit Codex Import Design

**Date:** 2026-05-26
**Status:** Approved
**Extends:** `2026-05-26-codex-switch-design.md`

## Goal

Add a read-only Cockpit Tools import source to `codex-switch` so accounts
previously saved by Cockpit can be discovered and copied into isolated
`CODEX_HOME` directories without executing or depending on Cockpit code.

## Confirmed Scope

- Scan Cockpit's current per-account JSON records by default.
- Optionally scan its full-backup ZIP archives.
- Deduplicate matching account records and select the newest token snapshot.
- Display only a masked email, record identifier, source, and freshness data.
- Import one selected snapshot into a newly named `codex-switch` account.
- Reject an import if the target account already exists.
- Do not modify Cockpit files, call Cockpit processes, or import arbitrary
  runtime/configuration state.

## Observed Input Layout

On macOS the default source root is:

```text
~/.antigravity_cockpit/
  codex_accounts.json
  codex_accounts/
    codex_<id>.json
  backups/
    cockpit_auto_backup_full_*.zip
```

The current per-account records and the optional ZIP member
`accounts/codex.json` contain records with an account `id`, `email`,
`account_id`, token timing/generation information, and a `tokens` object
containing `access_token`, `id_token`, and `refresh_token`.

The tool must treat all such input files as untrusted structured data:
validate required types and fields, ignore unrelated fields, never follow
symlinks as imported sources, and never print token values.

## CLI Surface

```bash
codex-switch import cockpit scan [--source <path>] [--include-backups]
codex-switch import cockpit apply <source-id> --as <account-name> \
  [--source <path>] [--include-backups]
```

`--source` defaults to `~/.antigravity_cockpit` and allows tests or users to
point at an exported directory. `--include-backups` adds ZIP archive records
to the current-record scan; it is opt-in because current records generally
contain the latest refreshed tokens.

## Scan And Selection

The scanner reads only:

```text
<source>/codex_accounts/codex_*.json
<source>/backups/*.zip -> accounts/codex.json   # only with --include-backups
```

The index file is not needed for import because the detailed account records
are self-contained. A scan record exposes:

- `SourceID`: the Cockpit record `id`, required for `apply`.
- `MaskedEmail`: preserve the first character of the local part and mask the
  remainder; never print a full email from the source.
- `Source`: `current` or the backup ZIP file name.
- `TokenGeneration` and `TokenUpdatedAt`, which contain no token material and
  let the user assess freshness.

For duplicate records representing the same account, use `account_id` as the
deduplication key, falling back to `id` when it is absent. Keep the candidate
with the highest `token_generation`; break ties with the newest
`token_updated_at`; prefer `current` over a backup when both are equal.

## Import Conversion

`apply <source-id> --as <account-name>` performs a fresh scan using the same
source options and selects the visible result whose `SourceID` matches
exactly. It creates the named managed account through the existing account
store, then atomically writes this private credential file:

```json
{
  "OPENAI_API_KEY": null,
  "tokens": {
    "id_token": "<source tokens.id_token>",
    "access_token": "<source tokens.access_token>",
    "refresh_token": "<source tokens.refresh_token>",
    "account_id": "<source account_id>"
  },
  "last_refresh": "<source token_updated_at converted from Unix seconds to RFC3339>"
}
```

All required token strings and `account_id` must be non-empty. Invalid or
incomplete source records may be reported during scanning as skipped records,
but must fail import rather than creating an unusable account.

The resulting target paths are:

```text
~/.codex-switch/accounts/<account-name>/account.toml
~/.codex-switch/accounts/<account-name>/home/auth.json
```

The new account directory remains private (`0700`), and `auth.json` is
written with mode `0600` and atomic replacement mechanics from `fsutil`.
Version 1 does not support `--replace`; this avoids accidental loss of
refreshed credentials already maintained in a managed home.

## Components

```text
internal/cockpit/       Read-only scan, ZIP handling, deduplication, masking,
                        and Codex auth.json conversion
internal/cli/           import cockpit scan/apply command wiring
README.md               usage and source-security guidance
```

`internal/cockpit` may depend on `internal/account` and `internal/fsutil` for
the final import write. It must not invoke `codex` or Cockpit processes.

## Safety And Error Handling

- Refuse source directories or record files that are symbolic links.
- Ignore ZIP members other than the exact `accounts/codex.json` path.
- Apply normal JSON parsing limits by reading only expected individual input
  files and rejecting malformed JSON.
- Never print tokens, full JSON records, or complete email addresses.
- Refuse unknown `source-id`, invalid target names, and existing target
  accounts.
- If creating the new account succeeds but writing converted credentials
  fails, remove only the just-created empty managed account directory so a
  partial import is not left behind.
- Do not attempt to harden permissions in the source Cockpit directory; the
  scanner may warn when source credential files are group/world-readable.

## Testing

Unit tests with temporary Cockpit fixture directories cover:

- Current record scanning and masked output data.
- Opt-in ZIP backup scanning.
- Deduplication by token generation/update time and current-source tie break.
- Malformed or incomplete source records.
- Refusal of symlink input.
- Exact auth conversion, secure target file permissions, and existing-target
  rejection.

CLI tests cover `import cockpit scan`, `import cockpit apply`, flags, masked
output, and verification that no token material is written to terminal
output.
