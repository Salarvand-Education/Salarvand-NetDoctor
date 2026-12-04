package checks

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
)

type sshSettings struct {
	Ports   []int
	Options map[string]string
}

func parseSSHDConfig(content string) ([]int, map[string]string) {
	ports := []int{}
	options := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		value := strings.Join(fields[1:], " ")
		if key == "port" {
			if port, err := strconv.Atoi(fields[1]); err == nil && port > 0 && port <= 65535 {
				ports = append(ports, port)
			}
			continue
		}
		// OpenSSH uses the first obtained value for most options.
		if _, exists := options[key]; !exists {
			options[key] = value
		}
	}
	return ports, options
}

func mergeSSHSettings(dst *sshSettings, ports []int, options map[string]string) {
	dst.Ports = append(dst.Ports, ports...)
	for key, value := range options {
		if _, exists := dst.Options[key]; !exists {
			dst.Options[key] = value
		}
	}
}

func detectSSHSettings(ctx context.Context, env *Env) sshSettings {
	settings := sshSettings{Options: map[string]string{}}
	// The effective configuration includes drop-ins and Match semantics.
	sshd := ""
	if path, err := env.Runner.LookPath("sshd"); err == nil {
		sshd = path
	} else if _, err := os.Stat("/usr/sbin/sshd"); err == nil {
		sshd = "/usr/sbin/sshd"
	}
	if sshd != "" {
		ctx, cancel := withTimeout(ctx, env)
		stdout, _, err := env.run(ctx, sshd, "-T")
		cancel()
		if err == nil {
			ports, options := parseSSHDConfig(stdout)
			mergeSSHSettings(&settings, ports, options)
		}
	}
	// Fallback and supplement: read the main file and drop-ins.
	if entries, err := filepath.Glob("/etc/ssh/sshd_config.d/*.conf"); err == nil {
		sort.Strings(entries)
		for _, path := range entries {
			if content, err := env.read(path); err == nil {
				ports, options := parseSSHDConfig(string(content))
				mergeSSHSettings(&settings, ports, options)
			}
		}
	}
	if content, err := env.read("/etc/ssh/sshd_config"); err == nil {
		ports, options := parseSSHDConfig(string(content))
		mergeSSHSettings(&settings, ports, options)
	}
	if value := os.Getenv("SSH_CONNECTION"); value != "" {
		if fields := strings.Fields(value); len(fields) == 4 {
			if port, err := strconv.Atoi(fields[3]); err == nil {
				settings.Ports = append(settings.Ports, port)
			}
		}
	}
	if len(settings.Ports) == 0 {
		settings.Ports = []int{22}
	}
	settings.Ports = uniqueSortedPorts(settings.Ports)
	return settings
}

func uniqueSortedPorts(ports []int) []int {
	seen := map[int]bool{}
	result := make([]int, 0, len(ports))
	for _, port := range ports {
		if port > 0 && port <= 65535 && !seen[port] {
			seen[port] = true
			result = append(result, port)
		}
	}
	sort.Ints(result)
	return result
}

// SSHPorts returns the effective SSH listening ports for the fix engine.
func SSHPorts(ctx context.Context, env *Env) []int {
	return detectSSHSettings(ctx, env).Ports
}

func sshServiceName(ctx context.Context, env *Env) string {
	if _, err := env.Runner.LookPath("systemctl"); err != nil {
		return ""
	}
	for _, name := range []string{"ssh", "sshd"} {
		ctx, cancel := withTimeout(ctx, env)
		_, _, err := env.run(ctx, "systemctl", "is-active", "--quiet", name)
		cancel()
		if err == nil {
			return name
		}
	}
	return ""
}

func checkSSH(ctx context.Context, env *Env) model.Check {
	check := baseCheck("ssh", "SSH access", "دسترسی SSH")
	settings := detectSSHSettings(ctx, env)
	service := sshServiceName(ctx, env)
	rootLogin := strings.ToLower(settings.Options["permitrootlogin"])
	passwordAuth := strings.ToLower(settings.Options["passwordauthentication"])
	check.Details = []string{
		env.detail("SSH port(s): %s", joinInts(settings.Ports)),
		env.detail("Active service: %s", valueOr(service, "not detected")),
		env.detail("PermitRootLogin: %s", valueOr(rootLogin, "unknown")),
		env.detail("PasswordAuthentication: %s", valueOr(passwordAuth, "unknown")),
	}
	if service == "" {
		check.Status = model.Fail
		check.Summary = text("No active SSH service was detected.", "سرویس SSH فعالی شناسایی نشد.")
		return check
	}
	switch {
	case rootLogin == "yes":
		check.Status = model.Warn
		check.Summary = text("SSH is active, but direct root login is enabled.", "SSH فعال است، اما ورود مستقیم root فعال است.")
	case passwordAuth == "yes":
		check.Status = model.Warn
		check.Summary = text("SSH is active, but password authentication is enabled.", "SSH فعال است، اما احراز هویت با گذرواژه فعال است.")
	default:
		check.Status = model.Pass
		check.Summary = text("SSH service and authentication settings look safe.", "سرویس SSH و تنظیمات احراز هویت مناسب به نظر می‌رسند.")
	}
	return check
}

func joinInts(values []int) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = strconv.Itoa(value)
	}
	return strings.Join(parts, ", ")
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func UFWAllowsPort(status string, port int) bool {
	for _, line := range strings.Split(status, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if fields[0] == fmt.Sprintf("%d/tcp", port) || fields[0] == fmt.Sprintf("%d", port) {
			for _, field := range fields[1:] {
				if field == "ALLOW" || field == "LIMIT" {
					return true
				}
			}
		}
	}
	return false
}

func checkFirewall(ctx context.Context, env *Env) model.Check {
	check := baseCheck("firewall", "Host firewall", "فایروال سرور")
	if _, err := env.Runner.LookPath("ufw"); err == nil {
		ctx, cancel := withTimeout(ctx, env)
		stdout, stderr, err := env.run(ctx, "ufw", "status")
		cancel()
		if err != nil {
			check.Status = model.Skip
			check.Summary = text("UFW is installed but its status could not be read.", "UFW نصب است اما وضعیت آن خوانده نشد.")
			check.Details = []string{env.detail("%s", strings.TrimSpace(stderr))}
			return check
		}
		if strings.Contains(stdout, "Status: active") {
			ports := SSHPorts(ctx, env)
			var missing []int
			for _, port := range ports {
				if !UFWAllowsPort(stdout, port) {
					missing = append(missing, port)
				}
			}
			check.Details = []string{env.detail("UFW is active."), env.detail("SSH port(s): %s", joinInts(ports))}
			if len(missing) > 0 {
				check.Status = model.Fail
				check.Summary = text("UFW is active but does not allow every detected SSH port.", "UFW فعال است اما همه پورت‌های SSH شناسایی‌شده را مجاز نمی‌داند.")
				check.Details = append(check.Details, env.detail("Missing SSH allow rule(s): %s", joinInts(missing)))
				check.FixID = "ssh-firewall"
				return check
			}
			check.Status = model.Pass
			check.Summary = text("UFW is active and allows the detected SSH port(s).", "UFW فعال است و پورت‌های SSH شناسایی‌شده را مجاز می‌داند.")
			return check
		}
		check.Details = append(check.Details, env.detail("UFW is installed but inactive."))
	}
	// Do not modify firewall state automatically; report other rule sets.
	if _, err := env.Runner.LookPath("nft"); err == nil {
		ctx, cancel := withTimeout(ctx, env)
		stdout, _, err := env.run(ctx, "nft", "list", "ruleset")
		cancel()
		if err == nil && strings.TrimSpace(stdout) != "" {
			check.Status = model.Info
			check.Summary = text("nftables rules are present; review them before enabling another firewall.", "قوانین nftables وجود دارد؛ پیش از فعال‌سازی فایروال دیگر آن‌ها را بررسی کنید.")
			return check
		}
	}
	check.Status = model.Warn
	check.Summary = text("No active host firewall was detected.", "فایروال فعالی روی سرور شناسایی نشد.")
	return check
}

func checkBBR(_ context.Context, env *Env) model.Check {
	check := baseCheck("bbr", "TCP BBR", "شتاب‌دهی TCP BBR")
	current := "unknown"
	if content, err := env.read("/proc/sys/net/ipv4/tcp_congestion_control"); err == nil {
		current = strings.TrimSpace(string(content))
	}
	available := ""
	if content, err := env.read("/proc/sys/net/ipv4/tcp_available_congestion_control"); err == nil {
		available = strings.TrimSpace(string(content))
	}
	qdisc := "unknown"
	if content, err := env.read("/proc/sys/net/core/default_qdisc"); err == nil {
		qdisc = strings.TrimSpace(string(content))
	}
	check.Details = []string{
		env.detail("Current congestion control: %s", current),
		env.detail("Available algorithms: %s", valueOr(available, "unknown")),
		env.detail("Default qdisc: %s", qdisc),
	}
	if current == "bbr" {
		check.Status = model.Pass
		check.Summary = text("TCP BBR is enabled.", "TCP BBR فعال است.")
		return check
	}
	if strings.Contains(" "+available+" ", " bbr ") {
		check.Status = model.Warn
		check.Summary = text("BBR is available but not enabled.", "BBR در دسترس است اما فعال نیست.")
		check.FixID = "bbr"
		return check
	}
	check.Status = model.Info
	check.Summary = text("BBR is not available in this kernel.", "BBR در این کرنل در دسترس نیست.")
	return check
}
