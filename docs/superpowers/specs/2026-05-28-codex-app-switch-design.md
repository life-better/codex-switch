# Codex App Account Switch Design

**Date:** 2026-05-28
**Status:** Approved
**Extends:** `2026-05-26-codex-switch-design.md`

## Goal

Add a managed desktop-App launch command to `codex-switch` so a user can
quit an existing Codex Desktop process and restart the App under one selected
isolated account home.

## Confirmed Scope

- Add `codex-switch app <account-name> [workspace-path] [--force]`.
- Start Codex Desktop through the stable official `codex app [PATH]`
  command, under the selected account's `CODEX_HOME`.
- On macOS, detect an already running Codex Desktop App and prompt before
  quitting and relaunching it.
- Let `--force` skip the confirmation prompt while still requesting a normal
  application quit rather than terminating the process forcefully.
- If a running App does not quit before a bounded timeout, fail without
  launching a second instance.
- Document that version 1 supports one active App account at a time and does
  not promise complete isolation of Electron user-interface state.

## Verified External Behavior

As of 2026-05-28, the installed `codex-cli 0.133.0` exposes:

```bash
codex app [PATH]
```

OpenAI's command reference marks `codex app` as stable and states that, on
macOS, it launches Codex Desktop and can open a workspace path. The installed
macOS application identifies itself as:

```text
CFBundleIdentifier = com.openai.codex
CFBundleExecutable = Codex
main process        = /Applications/Codex.app/Contents/MacOS/Codex
```

Observed child processes also use:

```text
~/Library/Application Support/Codex
```

for Electron-level data. This is why this design isolates the Codex runtime
home selected at launch, but does not claim that every desktop preference or
window-state artifact is account-specific.

## CLI Surface

```bash
codex-switch app <account-name> [workspace-path] [--force]
```

Examples:

```bash
codex-switch app rex ~/Documents/project-a
codex-switch app sclihuiming ~/Documents/project-a --force
```

`<account-name>` must already exist in the managed account store. The
workspace argument is optional and defaults to the process current working
directory. It is passed to `codex app` as a single workspace path argument.

## Launch Data Flow

For a selected account `rex`, the command resolves:

```text
~/.codex-switch/accounts/rex/home
```

and launches the official CLI with the same managed authentication setting
already used for terminal runs:

```bash
CODEX_HOME="$HOME/.codex-switch/accounts/rex/home" \
codex -c 'cli_auth_credentials_store="file"' app /absolute/workspace/path
```

The launch command inherits standard output and standard error so any Codex
installer, startup, or authentication failure is visible to the user.

## Existing-App Handling On macOS

The command first checks whether the Codex Desktop application with bundle
identifier `com.openai.codex` is running.

If no App instance is running, it launches the target account immediately.

If an App instance is running and `--force` is absent, the command asks:

```text
Codex App is running. Quit it and launch account rex? [y/N]
```

Any answer other than `y` (case-insensitive after trimming whitespace)
cancels the switch without modifying the running App.

If the user confirms, or if `--force` is set, the command requests that macOS
quit the application normally, then polls for it to disappear until a
bounded timeout expires. It must not issue `kill -9` or silently force-close
processes. If the App remains active at timeout, the command returns an error
and does not invoke `codex app`; this preserves an unambiguous active account.

The App-control implementation must be injectable in tests. Production
macOS behavior may use `osascript` System Events/application control for
running-state detection and graceful quit, but no GUI operation is executed
during unit tests.

## Platform Boundary

Version 1 exposes managed App switching only on macOS. On other operating
systems it returns a clear unsupported-platform error rather than pretending
the same application detection and quit semantics have been verified.

The official CLI supports launching Codex Desktop on Windows, but reliable
account-switch process control is outside this version's verified behavior.

## Isolation Boundary

The selected account controls Codex runtime state rooted at its home:

```text
~/.codex-switch/accounts/<account-name>/home/
```

This includes file-backed credentials, Codex configuration projected into
that home, and the runtime/session files that honor `CODEX_HOME`.

The feature does not claim account-specific isolation for desktop UI state
maintained by the Electron application under locations such as:

```text
~/Library/Application Support/Codex
```

Consequently:

- Switching accounts requires quitting the currently running Codex App.
- Running two account-isolated Codex Desktop windows concurrently is not
  supported by this command.
- CLI account concurrency remains supported through `codex-switch run`.

## Components

```text
internal/codex/       Add official `codex app` launch support using the
                      existing managed environment construction.
internal/app/         macOS desktop process controller abstraction:
                      detection, graceful quit, and timeout wait.
internal/cli/         Wire the `app` command, prompt, `--force`, workspace
                      resolution, and platform/control errors.
README.md             Add basic desktop switch examples and limitations.
docs/USAGE.zh-CN.md   Add detailed App switch usage and troubleshooting.
```

`internal/app` controls only the desktop application's lifecycle. It must not
read or modify credentials, sessions, or Cockpit data. `internal/codex`
continues to own construction of managed Codex subprocess launches.

## Safety And Error Handling

- Refuse unknown managed account names before interacting with the App.
- Resolve the workspace path before quitting an active App; an invalid
  workspace must not cause the user's current App session to be closed.
- Never copy an account's credentials into the default `~/.codex` home or
  into Electron UI storage.
- Preserve the existing forced file-credential-store guard.
- Make the prompt opt-out safe: EOF, blank input, or any answer other than
  `y` cancels.
- `--force` means skip prompt, not force-kill an unresponsive process.
- Report a timed-out normal quit explicitly and do not launch in that case.

## Testing

Unit tests cover:

- `internal/codex` generates a managed `codex ... app <path>` invocation with
  the target `CODEX_HOME` and file-backed credential-store override.
- The App lifecycle controller polls after a requested quit and reports a
  bounded timeout without force termination.

CLI tests use an injected App controller and stub Codex executable to cover:

- Starting the App when it is not already running.
- Defaulting the workspace path to the current directory.
- Prompt rejection leaves the existing App running and launches nothing.
- Prompt acceptance requests quit and then launches the selected account.
- `--force` requests quit without reading confirmation input.
- A quit timeout returns an error and launches nothing.
- Unknown accounts and invalid workspace paths are rejected before any quit.

Manual macOS verification after automated tests should:

- Start an authenticated managed account with `codex-switch app`.
- Confirm the correct account is active in Codex Desktop.
- Switch to a second account after accepting the quit prompt.
- Confirm `--force` restarts the application without a prompt.

Manual verification must be scheduled when no valuable Codex App thread is
currently running, because even graceful exit terminates active local work.

## References

- OpenAI Codex CLI command reference:
  <https://developers.openai.com/codex/cli/reference#codex-app>
- OpenAI Codex App settings:
  <https://developers.openai.com/codex/app/settings>
