package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	for _, arg := range []string{"version", "-v", "--version"} {
		t.Run(arg, func(t *testing.T) {
			out := captureStdout(t, func() {
				if err := run([]string{arg}); err != nil {
					t.Fatalf("run %q returned error: %v", arg, err)
				}
			})

			if !strings.Contains(out, "pulse") {
				t.Fatalf("version output missing binary name: %q", out)
			}
		})
	}
}

func TestRunHelpUsesLowercaseInvocation(t *testing.T) {
	out := captureStdout(t, func() {
		if err := run([]string{"help"}); err != nil {
			t.Fatalf("run help returned error: %v", err)
		}
	})

	if !strings.HasPrefix(out, "pulse ") {
		t.Fatalf("help output must start with the lowercase invocation: %q", out)
	}
	if strings.Contains(out, "Pulse ") {
		t.Fatalf("help output contains an uppercase invocation: %q", out)
	}
}

func TestRunWebRejectsUnknownOption(t *testing.T) {
	if err := runWeb([]string{"--bogus"}); err == nil {
		t.Fatal("expected an error for an unknown web option")
	}
	if err := runWeb([]string{"--addr"}); err == nil {
		t.Fatal("expected an error for a missing --addr value")
	}
}

func TestRunWebHelp(t *testing.T) {
	out := captureStdout(t, func() {
		if err := runWeb([]string{"--help"}); err != nil {
			t.Fatalf("runWeb --help returned error: %v", err)
		}
	})
	if !strings.Contains(out, "pulse web") {
		t.Fatalf("help output missing invocation: %q", out)
	}
}

func TestDisplayURL(t *testing.T) {
	cases := map[string]string{
		":8080":         "http://localhost:8080",
		"[::]:8080":     "http://localhost:8080",
		"0.0.0.0:9000":  "http://localhost:9000",
		"127.0.0.1:80":  "http://127.0.0.1:80",
		"localhost:123": "http://localhost:123",
		"http://x.test": "http://x.test",
	}
	for addr, want := range cases {
		if got := displayURL(addr); got != want {
			t.Errorf("displayURL(%q) = %q, want %q", addr, got, want)
		}
	}
}

// captureStdout redirects os.Stdout around fn and returns everything written.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()

	fn()

	if err := w.Close(); err != nil {
		t.Fatalf("close pipe: %v", err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read pipe: %v", err)
	}
	return string(out)
}
