package main

import (
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAskedRootHelpStartsWithTheVersion(t *testing.T) {
	t.Setenv("FITR_WIDTH", "80")
	old := os.Args
	os.Args = []string{"fitr", "--help"}
	t.Cleanup(func() { os.Args = old })
	stdout, stderr, code := captureCommandOutput(t, run)
	if code != exitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%q\n%s", code, stderr, stdout)
	}
	first, _, _ := strings.Cut(stdout, "\n")
	if !strings.HasPrefix(first, "fitr "+version) {
		t.Fatalf("first line = %q", first)
	}
}

func TestHelpUnknownCommandStaysAUsageError(t *testing.T) {
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdHelp(context.Background(), []string{"not-a-command"})
	})
	if code != exitUsage || stdout != "" || !strings.Contains(stderr, "error:") || !strings.Contains(stderr, "hint:") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestBadRunFlagDoesNotDumpHelp(t *testing.T) {
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdRun(context.Background(), []string{"model", "--not-a-flag"})
	})
	if code != exitUsage || stdout != "" || !strings.Contains(stderr, "error: unknown flag --not-a-flag") ||
		!strings.Contains(stderr, "hint: fitr run --help") ||
		strings.Contains(stderr, "flag provided but not defined") || strings.Contains(stderr, "usage:") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestTopLevelAndSubcommandFlagErrorHints(t *testing.T) {
	cases := []struct {
		name      string
		args      []string
		wantError string
		wantNote  string
		wantHint  string
	}{
		{
			name:      "top-level unknown flag",
			args:      []string{"fitr", "--bogus-flag"},
			wantError: "error: unknown flag --bogus-flag",
			wantHint:  "hint: fitr --help",
		},
		{
			name:      "top-level missing flag argument",
			args:      []string{"fitr", "--display"},
			wantError: "error: missing --display value",
			wantNote:  "note: auto|rich|plain|json|none",
			wantHint:  "hint: fitr --help",
		},
		{
			name:      "subcommand unknown flag",
			args:      []string{"fitr", "board", "--bogus"},
			wantError: "error: unknown flag --bogus",
			wantHint:  "hint: fitr board --help",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			old := os.Args
			os.Args = tc.args
			t.Cleanup(func() { os.Args = old })
			stdout, stderr, code := captureCommandOutput(t, run)
			if code != exitUsage || stdout != "" {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if !strings.Contains(stderr, tc.wantError) {
				t.Fatalf("stderr missing %q:\n%s", tc.wantError, stderr)
			}
			if tc.wantNote != "" && !strings.Contains(stderr, tc.wantNote) {
				t.Fatalf("stderr missing %q:\n%s", tc.wantNote, stderr)
			}
			if !strings.Contains(stderr, tc.wantHint) {
				t.Fatalf("stderr missing %q:\n%s", tc.wantHint, stderr)
			}
			if strings.Contains(stderr, "fitr fitr") {
				t.Fatalf("stderr repeated program name:\n%s", stderr)
			}
		})
	}
}

func TestFlagNoticeHints(t *testing.T) {
	newFS := func(name string) *flag.FlagSet {
		fs := flag.NewFlagSet(name, flag.ContinueOnError)
		fs.Int("ctx", 0, "context length")
		return fs
	}
	cases := []struct {
		name     string
		fs       *flag.FlagSet
		err      string
		wantMsg  string
		wantNote string
		wantHint string
	}{
		{"root fitr unknown", newFS("fitr"), "flag provided but not defined: -bogus", "unknown flag --bogus", "", "fitr --help"},
		{"root empty invalid", newFS(""), `invalid value "abc" for flag -ctx: parse error`, `invalid --ctx value "abc"`, "context length", "fitr --help"},
		{"root fitr missing arg", newFS("fitr"), "flag needs an argument: -ctx", "missing --ctx value", "context length", "fitr --help"},
		{"nil flagset", nil, "flag provided but not defined: -bogus", "unknown flag --bogus", "", "fitr --help"},
		{"subcommand unknown", newFS("board"), "flag provided but not defined: -bogus", "unknown flag --bogus", "", "fitr board --help"},
		{"nested subcommand", newFS("experiment context"), `invalid value "abc" for flag -ctx: parse error`, `invalid --ctx value "abc"`, "context length", "fitr experiment context --help"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg, note, hint := flagNotice(tc.fs, errors.New(tc.err))
			if msg != tc.wantMsg || note != tc.wantNote || hint != tc.wantHint {
				t.Fatalf("flagNotice() = (%q, %q, %q), want (%q, %q, %q)", msg, note, hint, tc.wantMsg, tc.wantNote, tc.wantHint)
			}
		})
	}
}
func TestDecisionCommandHelpNamesPositionalInputs(t *testing.T) {
	t.Setenv("FITR_WIDTH", "80")
	for _, tc := range []struct{ command, usage string }{
		{"advise", "fitr advise <model|file.gguf>"},
		{"doctor", "fitr doctor <model> [-n N]"},
		{"view", "fitr view [model|result.json]"},
		{"export", "fitr export <model>"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			stdout, stderr, code := captureCommandOutput(t, func() int {
				return cmdHelp(context.Background(), []string{tc.command})
			})
			if code != exitOK || stderr != "" || !strings.HasPrefix(stdout, "usage: "+tc.usage) {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}

func TestHelpPagesMatchTheWidthFixtures(t *testing.T) {
	pages := []struct {
		name string
		run  func() int
	}{
		{"main", func() int { writeMainHelp(os.Stdout); return exitOK }},
		{"run", func() int { return cmdRun(context.Background(), []string{"--help"}) }},
	}
	for _, width := range []string{"80", "40"} {
		t.Run(width, func(t *testing.T) {
			t.Setenv("FITR_WIDTH", width)
			for _, page := range pages {
				t.Run(page.name, func(t *testing.T) {
					got, stderr, code := captureCommandOutput(t, page.run)
					if code != exitOK || stderr != "" {
						t.Fatalf("exit=%d stderr=%q", code, stderr)
					}
					path := filepath.Join("testdata", "help-"+page.name+"-"+width+".txt")
					want, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if got != string(want) {
						t.Fatalf("help page drifted from %s\ngot:\n%s", path, got)
					}
				})
			}
		})
	}
}
