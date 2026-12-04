package checks

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
)

var commonPorts = map[int]string{
	22:    "SSH",
	53:    "DNS",
	80:    "HTTP",
	443:   "HTTPS / VPN",
	1194:  "OpenVPN",
	3306:  "MySQL",
	5432:  "PostgreSQL",
	8080:  "HTTP panel",
	8443:  "VPN panel",
	2053:  "VPN panel",
	51820: "WireGuard",
}

func parseProcNetPorts(content string, tcp bool) []int {
	ports := map[int]bool{}
	for index, line := range strings.Split(content, "\n") {
		if index == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		if tcp && fields[3] != "0A" {
			continue
		}
		if !tcp && fields[3] != "07" {
			continue
		}
		local := fields[1]
		_, portHex, ok := strings.Cut(local, ":")
		if !ok {
			continue
		}
		port, err := strconv.ParseInt(portHex, 16, 32)
		if err != nil || port <= 0 || port > 65535 {
			continue
		}
		ports[int(port)] = true
	}
	result := make([]int, 0, len(ports))
	for port := range ports {
		result = append(result, port)
	}
	sort.Ints(result)
	return result
}

func checkPorts(_ context.Context, env *Env) model.Check {
	check := baseCheck("ports", "Listening VPN and service ports", "پورت‌های فعال سرویس‌ها")
	tcpPorts := []int{}
	udpPorts := []int{}
	for _, item := range []struct {
		path string
		tcp  bool
		dest *[]int
	}{
		{path: "/proc/net/tcp", tcp: true, dest: &tcpPorts},
		{path: "/proc/net/tcp6", tcp: true, dest: &tcpPorts},
		{path: "/proc/net/udp", tcp: false, dest: &udpPorts},
		{path: "/proc/net/udp6", tcp: false, dest: &udpPorts},
	} {
		if content, err := env.read(item.path); err == nil {
			*item.dest = append(*item.dest, parseProcNetPorts(string(content), item.tcp)...)
		}
	}
	tcpPorts = uniqueSortedPorts(tcpPorts)
	udpPorts = uniqueSortedPorts(udpPorts)
	if len(tcpPorts)+len(udpPorts) == 0 {
		check.Status = model.Warn
		check.Summary = text("No listening TCP/UDP ports were detected.", "هیچ پورت TCP/UDP فعالی شناسایی نشد.")
		return check
	}
	check.Status = model.Info
	check.Summary = text(
		fmt.Sprintf("%d TCP and %d UDP listening port(s) detected.", len(tcpPorts), len(udpPorts)),
		fmt.Sprintf("%d پورت TCP و %d پورت UDP فعال شناسایی شد.", len(tcpPorts), len(udpPorts)),
	)
	for _, item := range []struct {
		name  string
		ports []int
	}{
		{name: "TCP", ports: tcpPorts},
		{name: "UDP", ports: udpPorts},
	} {
		if len(item.ports) == 0 {
			continue
		}
		if len(item.ports) > 40 {
			item.ports = item.ports[:40]
		}
		parts := make([]string, 0, len(item.ports))
		for _, port := range item.ports {
			if name := commonPorts[port]; name != "" {
				parts = append(parts, fmt.Sprintf("%d (%s)", port, name))
			} else {
				parts = append(parts, strconv.Itoa(port))
			}
		}
		check.Details = append(check.Details, env.detail("%s: %s", item.name, strings.Join(parts, ", ")))
	}
	return check
}

func detectKnownService(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "marzban"):
		return "Marzban"
	case strings.Contains(lower, "x-ui") || strings.Contains(lower, "xui"):
		return "x-ui"
	case strings.Contains(lower, "hiddify"):
		return "Hiddify"
	case strings.Contains(lower, "wireguard") || strings.Contains(lower, "wg-easy"):
		return "WireGuard"
	case strings.Contains(lower, "openvpn"):
		return "OpenVPN"
	default:
		return ""
	}
}

func checkVPNServices(ctx context.Context, env *Env) model.Check {
	check := baseCheck("vpn-services", "VPN panels and containers", "پنل‌ها و کانتینرهای VPN")
	found := map[string]bool{}
	dockerInstalled := false
	dockerRunning := false
	if _, err := env.Runner.LookPath("docker"); err == nil {
		dockerInstalled = true
		ctx, cancel := withTimeout(ctx, env)
		version, stderr, err := env.run(ctx, "docker", "info", "--format", "{{.ServerVersion}}")
		cancel()
		if err == nil {
			dockerRunning = true
			check.Details = append(check.Details, env.detail("Docker server: %s", strings.TrimSpace(version)))
			ctx, cancel = withTimeout(ctx, env)
			stdout, _, err := env.run(ctx, "docker", "ps", "--format", "{{.Names}}\t{{.Image}}")
			cancel()
			if err == nil {
				for _, line := range strings.Split(stdout, "\n") {
					if service := detectKnownService(line); service != "" {
						found[service] = true
					}
				}
			}
		} else {
			check.Details = append(check.Details, env.detail("Docker daemon is not reachable: %s", strings.TrimSpace(stderr)))
		}
	}
	for path, service := range map[string]string{
		"/opt/marzban":   "Marzban",
		"/etc/x-ui":      "x-ui",
		"/opt/hiddify":   "Hiddify",
		"/etc/wireguard": "WireGuard",
		"/etc/openvpn":   "OpenVPN",
	} {
		if _, err := os.Stat(path); err == nil {
			found[service] = true
		}
	}
	services := make([]string, 0, len(found))
	for service := range found {
		services = append(services, service)
	}
	sort.Strings(services)
	if len(services) > 0 {
		check.Details = append(check.Details, env.detail("Detected services: %s", strings.Join(services, ", ")))
	}
	switch {
	case len(services) > 0:
		check.Status = model.Pass
		check.Summary = text("Known VPN service(s) detected: "+strings.Join(services, ", "), "سرویس‌های VPN شناسایی‌شده: "+strings.Join(services, ", "))
	case dockerInstalled && !dockerRunning:
		check.Status = model.Warn
		check.Summary = text("Docker is installed but the daemon is not reachable.", "Docker نصب است اما daemon در دسترس نیست.")
	case dockerRunning:
		check.Status = model.Info
		check.Summary = text("Docker is running; no known VPN panel was detected.", "Docker در حال اجراست؛ پنل VPN شناخته‌شده‌ای شناسایی نشد.")
	default:
		check.Status = model.Info
		check.Summary = text("No known VPN panel or Docker installation was detected.", "پنل VPN یا Docker شناخته‌شده‌ای شناسایی نشد.")
	}
	return check
}
