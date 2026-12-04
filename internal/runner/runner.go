// Package runner isolates operating-system commands so checks and fixes can
// be tested without changing the host.
package runner

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"time"
)

type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, string, error)
	LookPath(file string) (string, error)
}

type OS struct{}

func (OS) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func (OS) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func Timeout(parent context.Context, fallback time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := parent.Deadline(); ok {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, fallback)
}

func ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
