package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/checks"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
)

type fakeRunner struct{}

func (fakeRunner) Run(context.Context, string, ...string) (string, string, error) {
	return "", "", nil
}
func (fakeRunner) LookPath(file string) (string, error) {
	return "/usr/bin/" + file, nil
}

func execute(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Execute(context.Background(), Options{
		Args:   args,
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
		Runner: fakeRunner{},
	})
	return code, stdout.String(), stderr.String()
}

func TestVersion(t *testing.T) {
	code, stdout, _ := execute("version")
	if code != 0 || !strings.Contains(stdout, Version) {
		t.Fatalf("code=%d stdout=%q", code, stdout)
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"--help"}, {"-h"}} {
		code, stdout, _ := execute(args...)
		if code != 0 || !strings.Contains(stdout, "netdoctor check") {
			t.Fatalf("args=%v code=%d stdout=%q", args, code, stdout)
		}
	}
}

func TestVersionFlags(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}} {
		code, stdout, _ := execute(args...)
		if code != 0 || !strings.Contains(stdout, Version) {
			t.Fatalf("args=%v code=%d stdout=%q", args, code, stdout)
		}
	}
}

func TestListFixes(t *testing.T) {
	code, stdout, _ := execute("list-fixes", "--lang", "fa")
	if code != 0 || !strings.Contains(stdout, "bbr") || !strings.Contains(stdout, "فعال‌سازی") {
		t.Fatalf("code=%d stdout=%q", code, stdout)
	}
}

func TestInvalidLanguage(t *testing.T) {
	for _, args := range [][]string{
		{"check", "--lang", "de"},
		{"fix", "--lang", "de"},
		{"rollback", "--lang", "de"},
		{"list-fixes", "--lang", "de"},
	} {
		code, _, stderr := execute(args...)
		if code != 1 || !strings.Contains(stderr, "unsupported language") {
			t.Fatalf("args=%v code=%d stderr=%q", args, code, stderr)
		}
	}
}

func TestSafeRunRecoversPanic(t *testing.T) {
	definition := checks.Definition{
		ID: "panic-test",
		Run: func(_ context.Context, _ *checks.Env) model.Check {
			panic("boom")
		},
	}
	check := safeRun(context.Background(), &checks.Env{}, definition)
	if check.Status != model.Fail || !strings.Contains(check.Summary.EN, "isolated") {
		t.Fatalf("unexpected check: %#v", check)
	}
}
