package app

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRunningUsesCodexBundleIdentifier(t *testing.T) {
	var script string
	controller := &macController{
		platform: "darwin",
		run: func(_ context.Context, name string, args ...string) (string, error) {
			if name != "osascript" {
				t.Fatalf("command = %q, want osascript", name)
			}
			script = strings.Join(args, " ")
			return "true\n", nil
		},
	}

	running, err := controller.Running(context.Background())
	if err != nil {
		t.Fatalf("Running() error = %v", err)
	}
	if !running {
		t.Fatal("Running() = false, want true")
	}
	if !strings.Contains(script, "com.openai.codex") {
		t.Fatalf("running script = %q, want bundle identifier", script)
	}
}

func TestQuitAndWaitStopsWhenCodexAppExits(t *testing.T) {
	var scripts []string
	states := []string{"true\n", "false\n"}
	controller := &macController{
		platform: "darwin",
		run: func(_ context.Context, _ string, args ...string) (string, error) {
			script := strings.Join(args, " ")
			scripts = append(scripts, script)
			if strings.Contains(script, "quit") {
				return "", nil
			}
			state := states[0]
			states = states[1:]
			return state, nil
		},
		now:      func() time.Time { return time.Unix(0, 0) },
		sleep:    func(time.Duration) {},
		timeout:  time.Second,
		interval: time.Millisecond,
	}

	if err := controller.QuitAndWait(context.Background()); err != nil {
		t.Fatalf("QuitAndWait() error = %v", err)
	}
	joined := strings.Join(scripts, "\n")
	if !strings.Contains(joined, `application id "com.openai.codex"`) ||
		strings.Contains(strings.ToLower(joined), "kill") {
		t.Fatalf("scripts = %q, want graceful quit only", joined)
	}
}

func TestQuitAndWaitTimesOutWithoutForceTermination(t *testing.T) {
	start := time.Unix(0, 0)
	times := []time.Time{start, start.Add(time.Second)}
	var scripts []string
	controller := &macController{
		platform: "darwin",
		run: func(_ context.Context, _ string, args ...string) (string, error) {
			script := strings.Join(args, " ")
			scripts = append(scripts, script)
			if strings.Contains(script, "quit") {
				return "", nil
			}
			return "true\n", nil
		},
		now: func() time.Time {
			value := times[0]
			if len(times) > 1 {
				times = times[1:]
			}
			return value
		},
		sleep:    func(time.Duration) {},
		timeout:  time.Second,
		interval: time.Millisecond,
	}

	err := controller.QuitAndWait(context.Background())
	if err == nil || !strings.Contains(err.Error(), "did not quit") {
		t.Fatalf("QuitAndWait() error = %v, want timeout", err)
	}
	if strings.Contains(strings.ToLower(strings.Join(scripts, "\n")), "kill") {
		t.Fatalf("scripts = %q, want no forced termination", scripts)
	}
}

func TestControllerRejectsUnsupportedPlatform(t *testing.T) {
	controller := &macController{platform: "linux"}

	_, err := controller.Running(context.Background())
	if err == nil || !strings.Contains(err.Error(), "macOS") {
		t.Fatalf("Running() error = %v, want platform error", err)
	}
}
