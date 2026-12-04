package fix

import (
	"context"
	"fmt"
	"strings"
)

func applyTimeSync(ctx context.Context, env *Env, manifest *Manifest) error {
	old := "no"
	if stdout, _, err := env.command(ctx, "timedatectl", "show", "-p", "NTP", "--value"); err == nil {
		if value := strings.ToLower(strings.TrimSpace(stdout)); value == "yes" || value == "no" {
			old = value
		}
	}
	stdout, stderr, err := env.command(ctx, "timedatectl", "set-ntp", "true")
	if err != nil {
		return fmt.Errorf("timedatectl failed: %s", strings.TrimSpace(stderr+stdout))
	}
	manifest.Actions = append(manifest.Actions, Action{Type: "ntp", OldValue: old})
	return nil
}
