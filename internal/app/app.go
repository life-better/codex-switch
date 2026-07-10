package app

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

var desktopAppNames = []string{"ChatGPT", "Codex"}

type Controller interface {
	Running(context.Context) (bool, error)
	QuitAndWait(context.Context) error
}

type commandRunner func(context.Context, string, ...string) (string, error)

type macController struct {
	platform string
	run      commandRunner
	now      func() time.Time
	sleep    func(time.Duration)
	timeout  time.Duration
	interval time.Duration
}

func NewController() Controller {
	return &macController{
		platform: runtime.GOOS,
		run:      execute,
		now:      time.Now,
		sleep:    time.Sleep,
		timeout:  10 * time.Second,
		interval: 200 * time.Millisecond,
	}
}

func (c *macController) Running(ctx context.Context) (bool, error) {
	if err := c.requireMacOS(); err != nil {
		return false, err
	}
	running, _, err := c.runningAppNames(ctx)
	if err != nil {
		return false, err
	}
	return running, nil
}

func (c *macController) QuitAndWait(ctx context.Context) error {
	if err := c.requireMacOS(); err != nil {
		return err
	}
	running, names, err := c.runningAppNames(ctx)
	if err != nil {
		return err
	}
	if !running {
		return nil
	}
	for _, name := range names {
		if _, err := c.runner()(ctx, "osascript", "-e", `tell application "`+name+`" to quit`); err != nil {
			return fmt.Errorf("quit ChatGPT desktop app: %w", err)
		}
	}

	deadline := c.clock()().Add(c.waitTimeout())
	for {
		running, err := c.Running(ctx)
		if err != nil {
			return err
		}
		if !running {
			return nil
		}
		if !c.clock()().Before(deadline) {
			return fmt.Errorf("ChatGPT desktop app did not quit within %s", c.waitTimeout())
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		c.pause()(c.pollInterval())
	}
}

func (c *macController) runningAppNames(ctx context.Context) (bool, []string, error) {
	var failures []string
	for _, name := range desktopAppNames {
		output, err := c.runner()(ctx, "osascript", "-e", `application "`+name+`" is running`)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		state, err := parseRunningOutput(output)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if state {
			return true, []string{name}, nil
		}
	}
	if len(failures) == len(desktopAppNames) {
		return false, nil, fmt.Errorf("detect ChatGPT desktop app: %s", strings.Join(failures, "; "))
	}
	return false, nil, nil
}

func parseRunningOutput(output string) (bool, error) {
	switch strings.TrimSpace(output) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("unexpected osascript output %q", strings.TrimSpace(output))
	}
}

func (c *macController) requireMacOS() error {
	if c.platform != "darwin" {
		return fmt.Errorf("ChatGPT desktop app account switching is supported on macOS only")
	}
	return nil
}

func (c *macController) runner() commandRunner {
	if c.run != nil {
		return c.run
	}
	return execute
}

func (c *macController) clock() func() time.Time {
	if c.now != nil {
		return c.now
	}
	return time.Now
}

func (c *macController) pause() func(time.Duration) {
	if c.sleep != nil {
		return c.sleep
	}
	return time.Sleep
}

func (c *macController) waitTimeout() time.Duration {
	if c.timeout > 0 {
		return c.timeout
	}
	return 10 * time.Second
}

func (c *macController) pollInterval() time.Duration {
	if c.interval > 0 {
		return c.interval
	}
	return 200 * time.Millisecond
}

func execute(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return stdout.String() + stderr.String(), err
	}
	return stdout.String(), nil
}
