package fix

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const bbrConfigPathDefault = "/etc/sysctl.d/99-salarvand-netdoctor.conf"

func readSysctl(env *Env, key string) string {
	root := env.ProcSysRoot
	if root == "" {
		root = "/proc/sys"
	}
	path := root + "/" + strings.ReplaceAll(key, ".", "/")
	content, err := env.read(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func bbrConfigPath(env *Env) string {
	if env.BBRConfig != "" {
		return env.BBRConfig
	}
	return bbrConfigPathDefault
}

func applyBBR(ctx context.Context, env *Env, manifest *Manifest) error {
	available := readSysctl(env, "net.ipv4.tcp_available_congestion_control")
	if !strings.Contains(" "+available+" ", " bbr ") {
		return fmt.Errorf("BBR is not available in this kernel")
	}
	oldCongestion := readSysctl(env, "net.ipv4.tcp_congestion_control")
	oldQdisc := readSysctl(env, "net.core.default_qdisc")
	if oldCongestion == "bbr" && oldQdisc == "fq" {
		return nil
	}
	configPath := bbrConfigPath(env)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return err
	}
	if err := backupFile(env, manifest, configPath); err != nil {
		return err
	}
	content := "# Managed by Salarvand NetDoctor\nnet.core.default_qdisc = fq\nnet.ipv4.tcp_congestion_control = bbr\n"
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		return err
	}
	// Record runtime values before applying anything so a partial sysctl
	// failure can also be rolled back.
	if oldQdisc != "" {
		manifest.Actions = append(manifest.Actions, Action{Type: "sysctl", Key: "net.core.default_qdisc", OldValue: oldQdisc})
	}
	if oldCongestion != "" {
		manifest.Actions = append(manifest.Actions, Action{Type: "sysctl", Key: "net.ipv4.tcp_congestion_control", OldValue: oldCongestion})
	}
	stdout, stderr, err := env.command(ctx, "sysctl", "-p", configPath)
	if err != nil {
		return fmt.Errorf("sysctl failed: %s", strings.TrimSpace(stderr+stdout))
	}
	if current := readSysctl(env, "net.ipv4.tcp_congestion_control"); current != "bbr" {
		return fmt.Errorf("BBR was configured but the active algorithm is %q", current)
	}
	return nil
}
