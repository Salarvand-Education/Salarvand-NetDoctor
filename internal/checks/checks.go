// Package checks implements read-only server diagnostics. Checks must never
// mutate the system; changes belong to the fix package.
package checks

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/redact"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/runner"
)

type Env struct {
	Runner          runner.Runner
	Lang            string
	Timeout         time.Duration
	ShowIdentifiers bool
	ReadFile        func(string) ([]byte, error)
	Now             func() time.Time
	DialContext     func(ctx context.Context, network, address string) (net.Conn, error)
}

func (e *Env) read(path string) ([]byte, error) {
	if e.ReadFile != nil {
		return e.ReadFile(path)
	}
	return os.ReadFile(path)
}

func (e *Env) run(ctx context.Context, name string, args ...string) (string, string, error) {
	return e.Runner.Run(ctx, name, args...)
}

func (e *Env) detail(format string, args ...any) string {
	return redact.Text(fmt.Sprintf(format, args...), e.ShowIdentifiers)
}

func (e *Env) dial(ctx context.Context, network, address string) (net.Conn, error) {
	if e.DialContext != nil {
		return e.DialContext(ctx, network, address)
	}
	dialer := &net.Dialer{Timeout: e.Timeout}
	return dialer.DialContext(ctx, network, address)
}

type Definition struct {
	ID  string
	Run func(context.Context, *Env) model.Check
}

func All() []Definition {
	return []Definition{
		{ID: "os", Run: checkOS},
		{ID: "resources", Run: checkResources},
		{ID: "time", Run: checkTime},
		{ID: "interfaces", Run: checkInterfaces},
		{ID: "route", Run: checkRoute},
		{ID: "dns", Run: checkDNS},
		{ID: "connectivity", Run: checkConnectivity},
		{ID: "mtu", Run: checkMTU},
		{ID: "ssh", Run: checkSSH},
		{ID: "firewall", Run: checkFirewall},
		{ID: "bbr", Run: checkBBR},
		{ID: "ports", Run: checkPorts},
		{ID: "vpn-services", Run: checkVPNServices},
	}
}

func text(en, fa string) model.Text {
	return model.Text{EN: en, FA: fa}
}

func baseCheck(id string, titleEN, titleFA string) model.Check {
	return model.Check{
		ID:    id,
		Title: text(titleEN, titleFA),
	}
}

func withTimeout(ctx context.Context, env *Env) (context.Context, context.CancelFunc) {
	if env.Timeout <= 0 {
		env.Timeout = 4 * time.Second
	}
	return runner.Timeout(ctx, env.Timeout)
}
