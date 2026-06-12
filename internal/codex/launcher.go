package codex

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

const credentialConfig = `cli_auth_credentials_store="file"`

type Launcher struct {
	Binary string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func (l Launcher) Login(ctx context.Context, home string, args []string) error {
	if err := rejectCredentialOverride(args); err != nil {
		return err
	}
	managed := append([]string{"login", "-c", credentialConfig}, args...)
	return l.execute(ctx, home, managed)
}

func (l Launcher) Run(ctx context.Context, home string, args []string) error {
	if err := rejectCredentialOverride(args); err != nil {
		return err
	}
	managed := append([]string{"-c", credentialConfig}, args...)
	return l.execute(ctx, home, managed)
}

func (l Launcher) App(ctx context.Context, home, workspace string) error {
	return l.execute(ctx, home, []string{"-c", credentialConfig, "app", workspace})
}

func (l Launcher) Version(ctx context.Context) (string, error) {
	output, err := l.capture(ctx, "", []string{"--version"})
	if err != nil {
		return output, fmt.Errorf("run codex: %w", err)
	}
	return output, nil
}

func (l Launcher) LoginStatus(ctx context.Context, home string) (string, error) {
	output, err := l.capture(ctx, home, []string{"login", "status", "-c", credentialConfig})
	if err != nil {
		return output, fmt.Errorf("run codex: %w", err)
	}
	return output, nil
}

func (l Launcher) execute(ctx context.Context, home string, args []string) error {
	binary := l.Binary
	if binary == "" {
		binary = "codex"
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = withHome(os.Environ(), home)
	cmd.Stdin = l.Stdin
	cmd.Stdout = l.Stdout
	cmd.Stderr = l.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run codex: %w", err)
	}
	return nil
}

func (l Launcher) capture(ctx context.Context, home string, args []string) (string, error) {
	binary := l.Binary
	if binary == "" {
		binary = "codex"
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	if home != "" {
		cmd.Env = withHome(os.Environ(), home)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return strings.TrimSpace(stdout.String() + stderr.String()), err
	}
	return strings.TrimSpace(stdout.String()), nil
}

func withHome(env []string, home string) []string {
	result := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, "CODEX_HOME=") {
			result = append(result, entry)
		}
	}
	return append(result, "CODEX_HOME="+home)
}

func rejectCredentialOverride(args []string) error {
	for i, arg := range args {
		if (arg == "-c" || arg == "--config") && i+1 < len(args) && hasCredentialConfig(args[i+1]) {
			return fmt.Errorf("cli_auth_credentials_store is managed by codex-switch")
		}
		if strings.HasPrefix(arg, "--config=") && hasCredentialConfig(strings.TrimPrefix(arg, "--config=")) {
			return fmt.Errorf("cli_auth_credentials_store is managed by codex-switch")
		}
		if strings.HasPrefix(arg, "-c=") && hasCredentialConfig(strings.TrimPrefix(arg, "-c=")) {
			return fmt.Errorf("cli_auth_credentials_store is managed by codex-switch")
		}
	}
	return nil
}

func hasCredentialConfig(value string) bool {
	return strings.Contains(value, "cli_auth_credentials_store")
}
