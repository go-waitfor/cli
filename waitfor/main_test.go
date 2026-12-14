package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-waitfor/waitfor/v2"
	"github.com/urfave/cli/v2"
)

func testApp(t *testing.T) *cli.App {
	t.Helper()
	for _, name := range []string{"WAITFOR_RESOURCE", "WAITFOR_ATTEMPTS", "WAITFOR_INTERVAL", "WAITFOR_MAX_INTERVAL"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	app := newApp()
	app.Writer = io.Discard
	app.ErrWriter = io.Discard
	// Inspect exit codes without letting urfave/cli exit the test process.
	app.ExitErrHandler = func(*cli.Context, error) {}
	return app
}

func TestSchemes(t *testing.T) {
	runner, err := newRunner()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"file", "http", "https", "mongodb", "mongodb+srv", "mysql", "postgres", "postgresql", "proc"}
	if got := runner.Resources().List(); !slices.Equal(got, want) {
		t.Fatalf("registered schemes = %v, want %v", got, want)
	}
	for _, scheme := range want {
		if _, err := runner.Resources().Resolve(scheme + "://localhost/test"); err != nil {
			t.Errorf("resolve %s: %v", scheme, err)
		}
	}
}

func TestConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name      string
		env       map[string]string
		args      []string
		resources []string
		attempts  uint64
		initial   time.Duration
		maximum   time.Duration
	}{
		{
			name: "defaults", args: []string{"-r", "file://a"},
			resources: []string{"file://a"}, attempts: 5, initial: 5 * time.Second, maximum: time.Minute,
		},
		{
			name:      "seconds",
			args:      []string{"-r", "file://a", "-r", "file://b", "-a", "0", "--interval", "3", "--max-interval", "30"},
			resources: []string{"file://a", "file://b"}, attempts: 0, initial: 3 * time.Second, maximum: 30 * time.Second,
		},
		{
			name:      "environment",
			env:       map[string]string{"RESOURCE": "file://a,http://b", "ATTEMPTS": "2", "INTERVAL": "500ms", "MAX_INTERVAL": "2"},
			resources: []string{"file://a", "http://b"}, attempts: 2, initial: 500 * time.Millisecond, maximum: 2 * time.Second,
		},
		{
			name:      "override",
			env:       map[string]string{"RESOURCE": "file://a", "ATTEMPTS": "10", "INTERVAL": "4", "MAX_INTERVAL": "30s"},
			args:      []string{"--resource", "file://b", "--attempts", "1", "--interval", "250ms", "--max-interval", "1m30s"},
			resources: []string{"file://b"}, attempts: 1, initial: 250 * time.Millisecond, maximum: 90 * time.Second,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := testApp(t)
			for key, value := range tc.env {
				t.Setenv("WAITFOR_"+key, value)
			}
			app.Action = func(c *cli.Context) error {
				if got := c.StringSlice("resource"); !slices.Equal(got, tc.resources) {
					t.Errorf("resources = %v, want %v", got, tc.resources)
				}
				if got := c.Uint64("attempts"); got != tc.attempts {
					t.Errorf("attempts = %d, want %d", got, tc.attempts)
				}
				for name, want := range map[string]time.Duration{"interval": tc.initial, "max-interval": tc.maximum} {
					if got := c.Generic(name).(*interval).Duration; got != want {
						t.Errorf("%s = %v, want %v", name, got, want)
					}
				}
				return nil
			}
			if err := app.Run(append([]string{"waitfor"}, tc.args...)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInputErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no resource", []string{"command"}, "resource"},
		{"no command", []string{"-r", "file://a"}, "executable is required"},
		{"malformed", []string{"-r", "file://a", "--interval", "1.5", "command"}, "interval"},
		{"overflow", []string{"-r", "file://a", "--max-interval", "9223372037", "command"}, "overflow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := testApp(t).Run(append([]string{"waitfor"}, tc.args...))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}

	app := testApp(t)
	t.Setenv("WAITFOR_INTERVAL", "invalid")
	if err := app.Run([]string{"waitfor", "-r", "file://a", "command"}); err == nil || !strings.Contains(err.Error(), "WAITFOR_INTERVAL") {
		t.Fatalf("expected invalid environment variable error, got %v", err)
	}
}

func TestInvalidOptionsBeforeReadiness(t *testing.T) {
	for _, args := range [][]string{
		{"--interval", "0"},
		{"--max-interval", "-1s"},
		{"--interval", "3s", "--max-interval", "2s"},
		{"-a", "18446744073709551615"},
	} {
		argv := append([]string{"waitfor", "-r", "unknown://unused"}, args...)
		err := testApp(t).Run(append(argv, "command"))
		if !errors.Is(err, waitfor.ErrInvalidOption) {
			t.Errorf("%v: expected invalid option, got %v", args, err)
		}
	}
}

func TestReadinessFailure(t *testing.T) {
	app := testApp(t)
	var out bytes.Buffer
	app.Writer = &out
	err := app.Run([]string{"waitfor", "-r", "unknown://user:secret@example.org/db?key=private", "unreachable-command"})
	if !errors.Is(err, waitfor.ErrResourceNotFound) || out.Len() != 0 {
		t.Fatalf("expected readiness failure before execution, got %v, output %q", err, out.String())
	}
	if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "private") {
		t.Fatal("wait error disclosed URL details")
	}
}

func TestRunAfterRetry(t *testing.T) {
	app := testApp(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()

	var out bytes.Buffer
	app.Writer = &out
	t.Setenv("WAITFOR_TEST_CHILD", "args")
	t.Setenv("WAITFOR_RESOURCE", server.URL+",file://./main_test.go")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := app.RunContext(ctx, []string{"waitfor", "-a", "2", "--interval", "1ms", "--max-interval", "2ms",
		os.Args[0], "-test.run=^TestChild$", "--", "two words", "--interval", "child"})
	if err != nil || calls.Load() != 2 || out.String() != `["two words" "--interval" "child"]` {
		t.Fatalf("err = %v, requests = %d, output = %q", err, calls.Load(), out.String())
	}
}

func TestLiveOutputAndExitCode(t *testing.T) {
	app := testApp(t)
	output, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	app.Writer = output
	t.Setenv("WAITFOR_TEST_CHILD", "stream")
	err = app.Run([]string{"waitfor", "-r", "file://./main_test.go", os.Args[0], "-test.run=^TestChild$", "--", output.Name()})
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("expected child exit 7, got %v", err)
	}
	got, err := os.ReadFile(output.Name())
	if err != nil || string(got) != "stdout\nstderr" {
		t.Fatalf("combined output = %q, err = %v", got, err)
	}
}

// TestChild runs in a child copy of the test binary, without a shell.
func TestChild(t *testing.T) {
	switch os.Getenv("WAITFOR_TEST_CHILD") {
	case "args":
		fmt.Printf("%q", flag.Args())
		os.Exit(0)
	case "stream":
		fmt.Println("stdout")
		// Only finish once the parent has forwarded stdout to its writer.
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if data, err := os.ReadFile(flag.Arg(0)); err == nil && string(data) == "stdout\n" {
				fmt.Fprint(os.Stderr, "stderr")
				os.Exit(7)
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("stdout was not streamed while the child was running")
	}
}
