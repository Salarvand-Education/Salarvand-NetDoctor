package fix

import (
	"context"
	"fmt"
	"strings"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/checks"
)

func applySSHFirewall(ctx context.Context, env *Env, manifest *Manifest) error {
	checkEnv := &checks.Env{
		Runner:          env.Runner,
		Lang:            env.Lang,
		Timeout:         env.Timeout,
		ShowIdentifiers: true,
	}
	ports := checks.SSHPorts(ctx, checkEnv)
	stdout, stderr, err := env.command(ctx, "ufw", "status")
	if err != nil {
		return fmt.Errorf("ufw status failed: %s", strings.TrimSpace(stderr))
	}
	if !strings.Contains(stdout, "Status: active") {
		return fmt.Errorf("UFW is not active; refusing to change firewall state automatically")
	}
	for _, port := range ports {
		if checks.UFWAllowsPort(stdout, port) {
			continue
		}
		stdout, stderr, err := env.command(ctx, "ufw", "allow", fmt.Sprintf("%d/tcp", port), "comment", "Salarvand NetDoctor - SSH")
		if err != nil {
			return fmt.Errorf("could not allow %d/tcp: %s", port, strings.TrimSpace(stderr+stdout))
		}
		manifest.Actions = append(manifest.Actions, Action{Type: "ufw-allow", Port: port})
	}
	return nil
}
