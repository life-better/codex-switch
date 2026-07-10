package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sclihuiming/codex-switch/internal/account"
	desktopapp "github.com/sclihuiming/codex-switch/internal/app"
	"github.com/sclihuiming/codex-switch/internal/cockpit"
	"github.com/sclihuiming/codex-switch/internal/codex"
	"github.com/sclihuiming/codex-switch/internal/diagnostic"
	"github.com/sclihuiming/codex-switch/internal/install"
	"github.com/sclihuiming/codex-switch/internal/localimport"
	"github.com/sclihuiming/codex-switch/internal/sharedconfig"
	"github.com/sclihuiming/codex-switch/internal/transfer"
	"github.com/sclihuiming/codex-switch/internal/upgrade"
)

type options struct {
	root            string
	binary          string
	stdin           io.Reader
	stdout          io.Writer
	stderr          io.Writer
	app             desktopapp.Controller
	desktopAppPaths []string
}

func New(stdin io.Reader, stdout, stderr io.Writer) *cobra.Command {
	return newCommand(stdin, stdout, stderr, desktopapp.NewController(), nil)
}

func newCommand(stdin io.Reader, stdout, stderr io.Writer, appController desktopapp.Controller, desktopAppPaths []string) *cobra.Command {
	opts := &options{root: defaultRoot(), stdin: stdin, stdout: stdout, stderr: stderr, app: appController, desktopAppPaths: desktopAppPaths}
	root := &cobra.Command{
		Use:           "codex-switch",
		Short:         "Run isolated Codex account homes",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.PersistentFlags().StringVar(&opts.root, "root", opts.root, "tool state directory")
	root.PersistentFlags().StringVar(&opts.binary, "codex", "codex", "codex executable")
	root.AddCommand(accountCommand(opts), loginCommand(opts), runCommand(opts), appCommand(opts), doctorCommand(opts), installCommand(opts), upgradeCommand(opts), configCommand(opts), contextCommand(opts), importCommand(opts), completionCommand(opts))
	return root
}

func ExitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}

func accountCommand(opts *options) *cobra.Command {
	command := &cobra.Command{Use: "account", Short: "Manage account homes"}
	command.AddCommand(&cobra.Command{
		Use:   "add <name>",
		Short: "Create an isolated account home",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			created, err := (account.Store{Root: opts.root}).Create(args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "created account %s at %s\n", created.Name, created.Home)
			return nil
		},
	})
	command.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List managed accounts",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			accounts, err := (account.Store{Root: opts.root}).List()
			if err != nil {
				return err
			}
			for _, item := range accounts {
				status := "not logged in"
				if item.Authenticated {
					status = "logged in"
				}
				fmt.Fprintf(opts.stdout, "%s\t%s\n", item.Name, status)
			}
			return nil
		},
	})
	command.AddCommand(accountShowCommand(opts), accountRenameCommand(opts), accountRemoveCommand(opts))
	command.AddCommand(accountStatusCommand(opts))
	return command
}

func accountShowCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:               "show <name>",
		Short:             "Show managed account details",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: accountNameCompletion(opts),
		RunE: func(command *cobra.Command, args []string) error {
			report := opts.checker().AccountStatus(command.Context(), args[0])
			printAccountReport(opts.stdout, report)
			if diagnostic.HasProblems(report) {
				return fmt.Errorf("account %s needs attention", args[0])
			}
			return nil
		},
	}
}

func accountRenameCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:               "rename <old> <new>",
		Short:             "Rename a managed account",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: accountNameCompletion(opts),
		RunE: func(_ *cobra.Command, args []string) error {
			renamed, err := (account.Store{Root: opts.root}).Rename(args[0], args[1])
			if err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "renamed account %s to %s at %s\n", args[0], renamed.Name, renamed.Home)
			return nil
		},
	}
}

func accountRemoveCommand(opts *options) *cobra.Command {
	var force bool
	command := &cobra.Command{
		Use:               "remove <name>",
		Short:             "Remove a managed account",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: accountNameCompletion(opts),
		RunE: func(command *cobra.Command, args []string) error {
			name := args[0]
			target, err := (account.Store{Root: opts.root}).Show(name)
			if err != nil {
				return err
			}
			if running, err := opts.app.Running(command.Context()); err == nil && running {
				fmt.Fprintln(opts.stdout, "warning: Codex App is currently running; this command will not quit it")
			}
			if !force {
				fmt.Fprintf(opts.stdout, "This will delete account %s and its CODEX_HOME at %s. Type %s to confirm: ", name, target.Home, name)
				answer, readErr := bufio.NewReader(opts.stdin).ReadString('\n')
				if readErr != nil && !errors.Is(readErr, io.EOF) {
					return readErr
				}
				if strings.TrimSpace(answer) != name {
					return fmt.Errorf("account removal cancelled")
				}
			}
			if err := (account.Store{Root: opts.root}).Remove(name); err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "removed account %s\n", name)
			return nil
		},
	}
	command.Flags().BoolVar(&force, "force", false, "remove without confirmation")
	return command
}

func accountStatusCommand(opts *options) *cobra.Command {
	var all bool
	command := &cobra.Command{
		Use:               "status [name]",
		Short:             "Diagnose managed account readiness",
		ValidArgsFunction: accountNameCompletion(opts),
		Args: func(_ *cobra.Command, args []string) error {
			if all && len(args) != 0 || !all && len(args) != 1 {
				return fmt.Errorf("provide one account name or use --all")
			}
			return nil
		},
		RunE: func(command *cobra.Command, args []string) error {
			checker := opts.checker()
			if all {
				reports := checker.AccountStatuses(command.Context())
				for i, report := range reports {
					if i > 0 {
						fmt.Fprintln(opts.stdout)
					}
					printAccountReport(opts.stdout, report)
				}
				if diagnostic.HasProblems(reports) {
					return fmt.Errorf("one or more account checks need attention")
				}
				return nil
			}
			report := checker.AccountStatus(command.Context(), args[0])
			printAccountReport(opts.stdout, report)
			if diagnostic.HasProblems(report) {
				return fmt.Errorf("account %s needs attention", args[0])
			}
			return nil
		},
	}
	command.Flags().BoolVar(&all, "all", false, "diagnose all managed accounts")
	return command
}

func loginCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:               "login <name> [-- <codex login args>]",
		Short:             "Log in within an isolated account home",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: accountNameCompletion(opts),
		RunE: func(command *cobra.Command, args []string) error {
			target, err := (account.Store{Root: opts.root}).Require(args[0])
			if err != nil {
				return err
			}
			return opts.launcher().Login(command.Context(), target.Home, trimSeparator(args[1:]))
		},
	}
}

func runCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:               "run <name> [-- <codex args>]",
		Short:             "Run Codex within an isolated account home",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: accountNameCompletion(opts),
		RunE: func(command *cobra.Command, args []string) error {
			target, err := (account.Store{Root: opts.root}).Require(args[0])
			if err != nil {
				return err
			}
			return opts.launcher().Run(command.Context(), target.Home, trimSeparator(args[1:]))
		},
	}
}

func appCommand(opts *options) *cobra.Command {
	var force bool
	command := &cobra.Command{
		Use:               "app <name> [workspace-path]",
		Short:             "Launch Codex Desktop with an isolated account home",
		Args:              cobra.RangeArgs(1, 2),
		ValidArgsFunction: accountNameCompletion(opts),
		RunE: func(command *cobra.Command, args []string) error {
			target, err := (account.Store{Root: opts.root}).Require(args[0])
			if err != nil {
				return err
			}
			workspaceArg := "."
			if len(args) == 2 {
				workspaceArg = args[1]
			}
			workspace, err := resolveWorkspace(workspaceArg)
			if err != nil {
				return err
			}
			running, err := opts.app.Running(command.Context())
			if err != nil {
				return err
			}
			if running {
				if !force {
					fmt.Fprintf(opts.stdout, "Codex App is running. Quit it and launch account %s? [y/N] ", target.Name)
					answer, readErr := bufio.NewReader(opts.stdin).ReadString('\n')
					if readErr != nil && !errors.Is(readErr, io.EOF) {
						return readErr
					}
					if strings.ToLower(strings.TrimSpace(answer)) != "y" {
						return fmt.Errorf("Codex App switch cancelled")
					}
				}
				if err := opts.app.QuitAndWait(command.Context()); err != nil {
					return err
				}
			}
			return opts.launcher().App(command.Context(), target.Home, workspace)
		},
	}
	command.Flags().BoolVar(&force, "force", false, "quit a running Codex App without prompting")
	return command
}

func doctorCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose Codex Switch readiness",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			report := opts.checker().Doctor(command.Context())
			printDoctorReport(opts.stdout, report)
			if diagnostic.HasProblems(report) {
				return fmt.Errorf("doctor found checks that need attention")
			}
			return nil
		},
	}
}

func installCommand(opts *options) *cobra.Command {
	var targetDir string
	var force bool
	command := &cobra.Command{
		Use:   "install",
		Short: "Install codex-switch into a bin directory",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if targetDir != "" {
				var err error
				targetDir, err = expandUserPath(targetDir)
				if err != nil {
					return err
				}
			}
			result, err := install.Run(install.Options{TargetDir: targetDir, PathEnv: os.Getenv("PATH"), Force: force})
			if err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "installed codex-switch to %s\n", result.TargetPath)
			fmt.Fprintf(opts.stdout, "installed cs to %s\n", result.AliasPath)
			if !result.InPath {
				fmt.Fprintf(opts.stdout, "add to PATH: %s\n", result.PathAdvice)
			}
			return nil
		},
	}
	command.Flags().StringVar(&targetDir, "to", "", "target install directory")
	command.Flags().BoolVar(&force, "force", false, "overwrite an existing installed binary")
	return command
}

func upgradeCommand(opts *options) *cobra.Command {
	var targetDir string
	var apiURL string
	command := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade codex-switch from the latest GitHub release",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if targetDir != "" {
				var err error
				targetDir, err = expandUserPath(targetDir)
				if err != nil {
					return err
				}
			}
			result, err := upgrade.Run(upgrade.Options{APIURL: apiURL, TargetDir: targetDir, PathEnv: os.Getenv("PATH")})
			if err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "upgraded codex-switch to %s (%s)\n", result.TargetPath, result.Version)
			fmt.Fprintf(opts.stdout, "upgraded cs to %s\n", result.AliasPath)
			if result.PathAdvice != "" {
				fmt.Fprintf(opts.stdout, "add to PATH: %s\n", result.PathAdvice)
			}
			return nil
		},
	}
	command.Flags().StringVar(&targetDir, "to", "", "target install directory")
	command.Flags().StringVar(&apiURL, "api-url", "", "GitHub latest release API URL")
	_ = command.Flags().MarkHidden("api-url")
	return command
}

func configCommand(opts *options) *cobra.Command {
	command := &cobra.Command{Use: "config", Short: "Manage shared configuration"}
	var force bool
	pull := &cobra.Command{
		Use:               "pull <name>",
		Short:             "Pull allowlisted configuration from an account",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: accountNameCompletion(opts),
		RunE: func(_ *cobra.Command, args []string) error {
			manager := sharedconfig.Manager{Root: opts.root}
			err := manager.Pull(args[0], force)
			if !errors.Is(err, sharedconfig.ErrConfirmationRequired) {
				if err == nil {
					fmt.Fprintf(opts.stdout, "pulled shared configuration from %s\n", args[0])
				}
				return err
			}
			fmt.Fprint(opts.stdout, "replace existing shared configuration? [y/N] ")
			answer, readErr := bufio.NewReader(opts.stdin).ReadString('\n')
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return readErr
			}
			if strings.ToLower(strings.TrimSpace(answer)) != "y" {
				return fmt.Errorf("shared configuration replacement cancelled")
			}
			if err := manager.Pull(args[0], true); err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "pulled shared configuration from %s\n", args[0])
			return nil
		},
	}
	pull.Flags().BoolVar(&force, "force", false, "replace shared configuration without prompting")
	var all bool
	syncCmd := &cobra.Command{
		Use:               "sync [name]",
		Short:             "Project shared configuration into account homes",
		ValidArgsFunction: accountNameCompletion(opts),
		Args: func(_ *cobra.Command, args []string) error {
			if all && len(args) != 0 || !all && len(args) != 1 {
				return fmt.Errorf("provide one account name or use --all")
			}
			return nil
		},
		RunE: func(_ *cobra.Command, args []string) error {
			names := args
			if all {
				accounts, err := (account.Store{Root: opts.root}).List()
				if err != nil {
					return err
				}
				names = make([]string, 0, len(accounts))
				for _, item := range accounts {
					names = append(names, item.Name)
				}
			}
			manager := sharedconfig.Manager{Root: opts.root}
			for _, name := range names {
				if err := manager.Sync(name); err != nil {
					return err
				}
				fmt.Fprintf(opts.stdout, "synced shared configuration to %s\n", name)
			}
			return nil
		},
	}
	syncCmd.Flags().BoolVar(&all, "all", false, "sync all managed accounts")
	command.AddCommand(pull, syncCmd)
	return command
}

func contextCommand(opts *options) *cobra.Command {
	command := &cobra.Command{Use: "context", Short: "Transfer session context"}
	var from, session, localSource string
	var fromLocal bool
	export := &cobra.Command{
		Use:   "export",
		Short: "Export a readable context artifact",
		RunE: func(command *cobra.Command, _ []string) error {
			if session == "" {
				return fmt.Errorf("--session is required")
			}
			if fromLocal && from != "" {
				return fmt.Errorf("use either --from or --from-local, not both")
			}
			if !fromLocal && from == "" {
				return fmt.Errorf("--from or --from-local is required")
			}
			if !fromLocal && command.Flags().Changed("source") {
				return fmt.Errorf("--source can only be used with --from-local")
			}
			manager := transfer.Manager{Root: opts.root}
			var artifact transfer.Artifact
			var err error
			if fromLocal {
				source, expandErr := expandUserPath(localSource)
				if expandErr != nil {
					return expandErr
				}
				artifact, err = manager.ExportLocal(source, session)
			} else {
				artifact, err = manager.Export(from, session)
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "exported transfer %s to %s\n", artifact.ID, artifact.ContextPath)
			return nil
		},
	}
	export.Flags().StringVar(&from, "from", "", "source account")
	export.Flags().BoolVar(&fromLocal, "from-local", false, "export from the default local Codex home")
	export.Flags().StringVar(&localSource, "source", defaultLocalSource(), "local Codex home directory containing sessions")
	export.Flags().StringVar(&session, "session", "", "source session id")

	var to, transferID string
	var dryRun bool
	importCmd := &cobra.Command{
		Use:   "import",
		Short: "Start a new session with exported context",
		RunE: func(command *cobra.Command, _ []string) error {
			if to == "" || transferID == "" {
				return fmt.Errorf("--to and --transfer are required")
			}
			plan, err := (transfer.Manager{Root: opts.root}).PlanImport(to, transferID)
			if err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "target account: %s\ncontext file: %s\n", plan.TargetAccount, plan.ContextPath)
			if plan.CWD != "" {
				fmt.Fprintf(opts.stdout, "working directory: %s\n", plan.CWD)
			}
			if dryRun {
				return nil
			}
			var args []string
			prompt := plan.Prompt
			if plan.CWD != "" {
				workspaceContext, err := copyContextToWorkspace(plan.CWD, transferID, plan.ContextPath)
				if err != nil {
					return err
				}
				args = append(args, "-C", plan.CWD)
				prompt = transfer.ContextPrompt(workspaceContext)
			} else {
				args = append(args, "--add-dir", plan.ArtifactDir)
			}
			args = append(args, prompt)
			return opts.launcher().Run(command.Context(), plan.Home, args)
		},
	}
	importCmd.Flags().StringVar(&to, "to", "", "target account")
	importCmd.Flags().StringVar(&transferID, "transfer", "", "transfer id")
	importCmd.Flags().BoolVar(&dryRun, "dry-run", false, "show planned import without starting Codex")
	command.AddCommand(export, importCmd)
	return command
}

func importCommand(opts *options) *cobra.Command {
	command := &cobra.Command{Use: "import", Short: "Import external account snapshots"}

	localCommand := &cobra.Command{Use: "local", Short: "Import the default local Codex auth.json"}
	var localSource string
	localScan := &cobra.Command{
		Use:   "scan",
		Short: "Inspect the default local Codex auth.json",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			source, err := expandUserPath(localSource)
			if err != nil {
				return err
			}
			summary, err := (localimport.Scanner{Source: source}).Scan()
			if err != nil {
				return err
			}
			fmt.Fprint(opts.stdout, summary.String())
			return nil
		},
	}
	localScan.Flags().StringVar(&localSource, "source", defaultLocalSource(), "Codex home directory containing auth.json")

	var localApplySource, localTargetName string
	localApply := &cobra.Command{
		Use:   "apply",
		Short: "Import the default local Codex auth.json into a new managed account",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if localTargetName == "" {
				return fmt.Errorf("--as is required")
			}
			source, err := expandUserPath(localApplySource)
			if err != nil {
				return err
			}
			imported, err := (localimport.Scanner{Source: source}).Import(opts.root, localTargetName)
			if err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "imported local Codex auth from %s as account %s at %s\n", source, imported.Name, imported.Home)
			return nil
		},
	}
	localApply.Flags().StringVar(&localTargetName, "as", "", "new managed account name")
	localApply.Flags().StringVar(&localApplySource, "source", defaultLocalSource(), "Codex home directory containing auth.json")
	localCommand.AddCommand(localScan, localApply)

	cockpitCommand := &cobra.Command{Use: "cockpit", Short: "Import read-only Cockpit Codex snapshots"}
	var source string
	var includeBackups bool
	scan := &cobra.Command{
		Use:   "scan",
		Short: "List importable Cockpit Codex snapshots",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			candidates, err := (cockpit.Scanner{Source: source, IncludeBackups: includeBackups}).Scan()
			if err != nil {
				return err
			}
			for _, candidate := range candidates {
				fmt.Fprintf(opts.stdout, "%s\t%s\tgeneration=%d\tupdated=%s\tsource=%s\n",
					candidate.SourceID, candidate.MaskedEmail, candidate.TokenGeneration,
					candidate.TokenUpdatedAt.Format("2006-01-02T15:04:05Z07:00"), candidate.Source)
			}
			return nil
		},
	}
	scan.Flags().StringVar(&source, "source", defaultCockpitSource(), "Cockpit data directory")
	scan.Flags().BoolVar(&includeBackups, "include-backups", false, "include full-backup ZIP snapshots")

	var applySource, targetName string
	var applyBackups bool
	apply := &cobra.Command{
		Use:   "apply <source-id>",
		Short: "Import one Cockpit snapshot into a new managed account",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if targetName == "" {
				return fmt.Errorf("--as is required")
			}
			imported, err := (cockpit.Scanner{Source: applySource, IncludeBackups: applyBackups}).Import(opts.root, args[0], targetName)
			if err != nil {
				return err
			}
			fmt.Fprintf(opts.stdout, "imported Cockpit snapshot %s as account %s at %s\n", args[0], imported.Name, imported.Home)
			return nil
		},
	}
	apply.Flags().StringVar(&targetName, "as", "", "new managed account name")
	apply.Flags().StringVar(&applySource, "source", defaultCockpitSource(), "Cockpit data directory")
	apply.Flags().BoolVar(&applyBackups, "include-backups", false, "include full-backup ZIP snapshots")
	cockpitCommand.AddCommand(scan, apply)
	command.AddCommand(localCommand, cockpitCommand)
	return command
}

func (o *options) launcher() codex.Launcher {
	return codex.Launcher{Binary: o.binary, AppPaths: o.desktopAppPaths, Stdin: o.stdin, Stdout: o.stdout, Stderr: o.stderr}
}

func (o *options) checker() diagnostic.Checker {
	return diagnostic.Checker{Root: o.root, Binary: o.binary, Codex: codex.Launcher{Binary: o.binary}, App: o.app}
}

func printDoctorReport(out io.Writer, report diagnostic.DoctorReport) {
	fmt.Fprintf(out, "state root: %s\n", report.Root)
	fmt.Fprintf(out, "codex binary: %s\n", report.CodexBinary)
	if report.CodexPath != "" {
		fmt.Fprintf(out, "codex path: %s\n", report.CodexPath)
	}
	if report.CodexVersion != "" {
		fmt.Fprintf(out, "codex version: %s\n", report.CodexVersion)
	}
	if report.CodexError != "" {
		fmt.Fprintf(out, "codex error: %s\n", report.CodexError)
	}
	fmt.Fprintf(out, "accounts: %d\n", report.AccountCount)
	fmt.Fprintf(out, "codex app: %s\n", report.AppStatus)
	if report.AppError != "" {
		fmt.Fprintf(out, "codex app error: %s\n", report.AppError)
	}
	if len(report.AccountSummaries) > 0 {
		fmt.Fprintln(out, "account summary:")
		for _, accountReport := range report.AccountSummaries {
			fmt.Fprintf(out, "%s\t%s\t%s\n", accountReport.Name, accountReport.Level, accountReport.Recommendation)
		}
	}
}

func printAccountReport(out io.Writer, report diagnostic.AccountReport) {
	fmt.Fprintf(out, "account: %s\n", report.Name)
	if report.Home != "" {
		fmt.Fprintf(out, "home: %s\n", report.Home)
	}
	if report.Auth.Exists {
		fmt.Fprintf(out, "auth.json: exists, mode %s\n", report.Auth.Mode)
	} else {
		fmt.Fprintln(out, "auth.json: missing")
	}
	fmt.Fprintf(out, "login status: %s\n", report.LoginStatus)
	if report.Recommendation != "" {
		fmt.Fprintf(out, "recommendation: %s\n", report.Recommendation)
	}
}

func defaultRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".codex-switch"
	}
	return filepath.Join(home, ".codex-switch")
}

func defaultCockpitSource() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".antigravity_cockpit"
	}
	return filepath.Join(home, ".antigravity_cockpit")
}

func defaultLocalSource() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".codex"
	}
	return filepath.Join(home, ".codex")
}

func resolveWorkspace(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve workspace %q: %w", path, err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", fmt.Errorf("workspace %q: %w", path, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace %q is not a directory", path)
	}
	return absolute, nil
}

func expandUserPath(path string) (string, error) {
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return home, nil
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

func trimSeparator(args []string) []string {
	if len(args) > 0 && args[0] == "--" {
		return args[1:]
	}
	return args
}

func copyContextToWorkspace(workspace, transferID, contextPath string) (string, error) {
	data, err := os.ReadFile(contextPath)
	if err != nil {
		return "", fmt.Errorf("read transfer context: %w", err)
	}
	target := filepath.Join(workspace, ".codex-switch-context-"+filepath.Base(transferID)+".md")
	tmp, err := os.CreateTemp(workspace, ".codex-switch-context-*.tmp")
	if err != nil {
		return "", fmt.Errorf("stage workspace context: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("set workspace context permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("write workspace context: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("sync workspace context: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close workspace context: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return "", fmt.Errorf("install workspace context: %w", err)
	}
	cleanup = false
	return target, nil
}

func accountNameCompletion(opts *options) func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		accounts, err := (account.Store{Root: opts.root}).List()
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		var completions []string
		for _, a := range accounts {
			status := "not logged in"
			if a.Authenticated {
				status = "logged in"
			}
			completions = append(completions, cobra.CompletionWithDesc(a.Name, status))
		}
		return completions, cobra.ShellCompDirectiveNoFileComp
	}
}

func completionCommand(opts *options) *cobra.Command {
	var shell string
	cmd := &cobra.Command{
		Use:   "completion",
		Short: "Install shell completion",
		Long: `Install shell completion permanently.

Auto-detects your shell from $SHELL, or specify one with --shell.
When run interactively, installs the completion script directly.
When piped, outputs the script to stdout.`,
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if shell == "" {
				shell = filepath.Base(os.Getenv("SHELL"))
			}
			shell = strings.ToLower(shell)
			root := command.Root()
			switch shell {
			case "zsh":
				return installZshCompletion(opts, root)
			case "bash":
				return installBashCompletion(opts, root)
			default:
				return fmt.Errorf("unsupported shell: %s (use --shell zsh|bash)", shell)
			}
		},
	}
	cmd.Flags().StringVar(&shell, "shell", "", "shell type (default: auto-detect from $SHELL)")
	return cmd
}

func installZshCompletion(opts *options, root *cobra.Command) error {
	if !isTerminal(opts.stdout) {
		return writeZshCompletion(opts.stdout, root)
	}
	dir := filepath.Join(userHome(), ".zsh", "completions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create completions dir: %w", err)
	}
	dest := filepath.Join(dir, "_codex-switch")
	if err := writeZshCompletionFile(dest, root); err != nil {
		return err
	}
	rc := zshrc()
	if !fpathContains(dir) {
		if err := appendToFile(rc, fmt.Sprintf("\nfpath=(%s $fpath)\n", dir)); err != nil {
			return fmt.Errorf("update .zshrc: %w", err)
		}
	}
	if !fileContains(rc, "compinit") {
		if err := appendToFile(rc, "\nautoload -Uz compinit && compinit\n"); err != nil {
			return fmt.Errorf("update .zshrc: %w", err)
		}
	}
	fmt.Fprintf(opts.stdout, "installed zsh completions to %s\n", dest)
	fmt.Fprintln(opts.stdout, "restart your shell or run: source ~/.zshrc")
	return nil
}

func installBashCompletion(opts *options, root *cobra.Command) error {
	if !isTerminal(opts.stdout) {
		return writeBashCompletion(opts.stdout, root)
	}
	dir := filepath.Join(userHome(), ".local", "share", "bash-completion", "completions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create completions dir: %w", err)
	}
	dest := filepath.Join(dir, "codex-switch")
	if err := writeBashCompletionFile(dest, root); err != nil {
		return err
	}
	aliasDest := filepath.Join(dir, "cs")
	if err := writeBashCompletionFile(aliasDest, root); err != nil {
		return err
	}
	if !fileContains(bashrc(), dir) {
		if err := appendToFile(bashrc(), fmt.Sprintf("\nsource %s\n", dest)); err != nil {
			return fmt.Errorf("update .bashrc: %w", err)
		}
	}
	fmt.Fprintf(opts.stdout, "installed bash completions to %s\n", dest)
	fmt.Fprintf(opts.stdout, "installed bash completions to %s\n", aliasDest)
	fmt.Fprintln(opts.stdout, "restart your shell or run: source ~/.bashrc")
	return nil
}

func writeZshCompletion(out io.Writer, root *cobra.Command) error {
	script, err := zshCompletionScript(root)
	if err != nil {
		return err
	}
	_, err = out.Write(script)
	return err
}

func writeZshCompletionFile(path string, root *cobra.Command) error {
	script, err := zshCompletionScript(root)
	if err != nil {
		return err
	}
	return os.WriteFile(path, script, 0o644)
}

func zshCompletionScript(root *cobra.Command) ([]byte, error) {
	var buf bytes.Buffer
	if err := root.GenZshCompletion(&buf); err != nil {
		return nil, err
	}
	script := buf.String()
	script = strings.Replace(script, "#compdef codex-switch\n", "#compdef codex-switch cs\n", 1)
	script = strings.Replace(script, "compdef _codex-switch codex-switch\n", "compdef _codex-switch codex-switch cs\n", 1)
	return []byte(script), nil
}

func writeBashCompletion(out io.Writer, root *cobra.Command) error {
	script, err := bashCompletionScript(root)
	if err != nil {
		return err
	}
	_, err = out.Write(script)
	return err
}

func writeBashCompletionFile(path string, root *cobra.Command) error {
	script, err := bashCompletionScript(root)
	if err != nil {
		return err
	}
	return os.WriteFile(path, script, 0o644)
}

func bashCompletionScript(root *cobra.Command) ([]byte, error) {
	var buf bytes.Buffer
	if err := root.GenBashCompletionV2(&buf, true); err != nil {
		return nil, err
	}
	script := buf.String()
	script = strings.Replace(script,
		"complete -o default -F __start_codex-switch codex-switch\n",
		"complete -o default -F __start_codex-switch codex-switch\n    complete -o default -F __start_codex-switch cs\n",
		1,
	)
	script = strings.Replace(script,
		"complete -o default -o nospace -F __start_codex-switch codex-switch\n",
		"complete -o default -o nospace -F __start_codex-switch codex-switch\n    complete -o default -o nospace -F __start_codex-switch cs\n",
		1,
	)
	return []byte(script), nil
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	if f != os.Stdout && f != os.Stderr {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	// Character device means interactive terminal; pipe or regular file means non-interactive.
	return fi.Mode()&os.ModeCharDevice != 0
}

func userHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

func zshrc() string  { return filepath.Join(userHome(), ".zshrc") }
func bashrc() string { return filepath.Join(userHome(), ".bashrc") }

func fpathContains(dir string) bool {
	fpath := os.Getenv("FPATH")
	for _, p := range filepath.SplitList(fpath) {
		if p == dir {
			return true
		}
	}
	data, err := os.ReadFile(zshrc())
	if err != nil {
		return false
	}
	return strings.Contains(string(data), dir)
}

func fileContains(path, substr string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return strings.Contains(string(data), substr)
}

func appendToFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(content)
	return err
}
