package diagnostic

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sclihuiming/codex-switch/internal/account"
	desktopapp "github.com/sclihuiming/codex-switch/internal/app"
	"github.com/sclihuiming/codex-switch/internal/codex"
)

type Level string

const (
	OK    Level = "ok"
	Warn  Level = "warn"
	Error Level = "error"
)

type Codex interface {
	Version(context.Context) (string, error)
	LoginStatus(context.Context, string) (string, error)
}

type App interface {
	Running(context.Context) (bool, error)
}

type Checker struct {
	Root   string
	Binary string
	Codex  Codex
	App    App
}

type DoctorReport struct {
	Level            Level
	Root             string
	CodexBinary      string
	CodexPath        string
	CodexVersion     string
	CodexError       string
	AccountCount     int
	AppStatus        string
	AppError         string
	AccountSummaries []AccountReport
}

type AccountReport struct {
	Level          Level
	Name           string
	Home           string
	Auth           AuthReport
	LoginStatus    string
	LoginDetail    string
	Recommendation string
}

type AuthReport struct {
	Path    string
	Exists  bool
	Mode    string
	Private bool
	Error   string
}

func (c Checker) Doctor(ctx context.Context) DoctorReport {
	report := DoctorReport{
		Level:       OK,
		Root:        c.Root,
		CodexBinary: c.codexBinary(),
	}
	if path, err := exec.LookPath(report.CodexBinary); err == nil {
		report.CodexPath = path
	} else {
		report.CodexError = err.Error()
		report.Level = Error
	}
	if version, err := c.codex().Version(ctx); err == nil {
		report.CodexVersion = version
	} else {
		report.CodexError = err.Error()
		report.Level = Error
	}
	if accounts, err := (account.Store{Root: c.Root}).List(); err == nil {
		report.AccountCount = len(accounts)
		report.AccountSummaries = make([]AccountReport, 0, len(accounts))
		for _, item := range accounts {
			accountReport := c.AccountStatus(ctx, item.Name)
			report.AccountSummaries = append(report.AccountSummaries, accountReport)
			report.Level = maxLevel(report.Level, accountReport.Level)
		}
	} else {
		report.CodexError = err.Error()
		report.Level = Error
	}
	if running, err := c.app().Running(ctx); err == nil {
		if running {
			report.AppStatus = "running"
		} else {
			report.AppStatus = "not running"
		}
	} else {
		report.AppStatus = "unknown"
		report.AppError = err.Error()
		if runtime.GOOS == "darwin" {
			report.Level = maxLevel(report.Level, Warn)
		}
	}
	return report
}

func (c Checker) AccountStatuses(ctx context.Context) []AccountReport {
	accounts, err := (account.Store{Root: c.Root}).List()
	if err != nil {
		return []AccountReport{{
			Level:          Error,
			LoginStatus:    "failed",
			Recommendation: err.Error(),
		}}
	}
	reports := make([]AccountReport, 0, len(accounts))
	for _, item := range accounts {
		reports = append(reports, c.AccountStatus(ctx, item.Name))
	}
	return reports
}

func (c Checker) AccountStatus(ctx context.Context, name string) AccountReport {
	target, err := (account.Store{Root: c.Root}).Require(name)
	if err != nil {
		return AccountReport{
			Level:          Error,
			Name:           name,
			LoginStatus:    "failed",
			Recommendation: err.Error(),
		}
	}
	report := AccountReport{
		Level: OK,
		Name:  target.Name,
		Home:  target.Home,
		Auth:  inspectAuth(filepath.Join(target.Home, "auth.json")),
	}
	report.Level = maxLevel(report.Level, authLevel(report.Auth))
	if !report.Auth.Exists {
		report.LoginStatus = "failed"
		report.Level = Error
		report.Recommendation = loginRecommendation(target.Name)
		return report
	}
	output, loginErr := c.codex().LoginStatus(ctx, target.Home)
	if loginErr != nil {
		report.LoginStatus = "failed"
		report.LoginDetail = oneLine(output)
		report.Level = Error
		report.Recommendation = loginRecommendation(target.Name)
		return report
	}
	report.LoginStatus = "ok"
	report.LoginDetail = oneLine(output)
	if report.Level == OK {
		report.Recommendation = "ready"
	} else if !report.Auth.Private {
		report.Recommendation = fmt.Sprintf("run chmod 600 %s", report.Auth.Path)
	}
	return report
}

func HasProblems(reports ...interface{}) bool {
	for _, report := range reports {
		switch item := report.(type) {
		case DoctorReport:
			if item.Level != OK {
				return true
			}
		case AccountReport:
			if item.Level != OK {
				return true
			}
		case []AccountReport:
			for _, accountReport := range item {
				if accountReport.Level != OK {
					return true
				}
			}
		}
	}
	return false
}

func (r AccountReport) String() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "account: %s\n", r.Name)
	if r.Home != "" {
		fmt.Fprintf(&builder, "home: %s\n", r.Home)
	}
	if r.Auth.Exists {
		fmt.Fprintf(&builder, "auth.json: exists, mode %s\n", r.Auth.Mode)
	} else {
		fmt.Fprint(&builder, "auth.json: missing\n")
	}
	fmt.Fprintf(&builder, "login status: %s\n", r.LoginStatus)
	if r.Recommendation != "" {
		fmt.Fprintf(&builder, "recommendation: %s\n", r.Recommendation)
	}
	return builder.String()
}

func inspectAuth(path string) AuthReport {
	report := AuthReport{Path: path}
	info, err := os.Stat(path)
	if err != nil {
		if !os.IsNotExist(err) {
			report.Error = err.Error()
		}
		return report
	}
	report.Exists = true
	mode := info.Mode().Perm()
	report.Mode = fmt.Sprintf("%04o", mode)
	report.Private = mode&0o077 == 0
	return report
}

func authLevel(auth AuthReport) Level {
	if auth.Error != "" || !auth.Exists {
		return Error
	}
	if !auth.Private {
		return Warn
	}
	return OK
}

func loginRecommendation(name string) string {
	return fmt.Sprintf("run codex-switch login %s -- --device-auth", name)
}

func oneLine(value string) string {
	lines := strings.Fields(strings.TrimSpace(value))
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, " ")
}

func maxLevel(a, b Level) Level {
	if a == Error || b == Error {
		return Error
	}
	if a == Warn || b == Warn {
		return Warn
	}
	return OK
}

func (c Checker) codexBinary() string {
	if c.Binary != "" {
		return c.Binary
	}
	return "codex"
}

func (c Checker) codex() Codex {
	if c.Codex != nil {
		return c.Codex
	}
	return codex.Launcher{Binary: c.codexBinary()}
}

func (c Checker) app() App {
	if c.App != nil {
		return c.App
	}
	return desktopapp.NewController()
}
