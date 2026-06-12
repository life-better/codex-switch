package app

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const bundleID = "com.openai.codex"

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
	output, err := c.runner()(ctx, "osascript", "-e",
		`application id "`+bundleID+`" is running`)
	if err != nil {
		return false, fmt.Errorf("detect Codex App: %w", err)
	}
	switch strings.TrimSpace(output) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("detect Codex App: unexpected osascript output %q", strings.TrimSpace(output))
	}
}

func (c *macController) QuitAndWait(ctx context.Context) error {
	if err := c.requireMacOS(); err != nil {
		return err
	}
	if _, err := c.runner()(ctx, "osascript", "-e", `tell application id "`+bundleID+`" to quit`); err != nil {
		return fmt.Errorf("quit Codex App: %w", err)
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
			return fmt.Errorf("Codex App did not quit within %s", c.waitTimeout())
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		c.pause()(c.pollInterval())
	}
}

func (c *macController) requireMacOS() error {
	if c.platform != "darwin" {
		return fmt.Errorf("Codex App account switching is supported on macOS only")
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
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(output), err
}
