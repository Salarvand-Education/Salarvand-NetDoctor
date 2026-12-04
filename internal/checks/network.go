package checks

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/redact"
)

func checkInterfaces(_ context.Context, env *Env) model.Check {
	check := baseCheck("interfaces", "Network interfaces", "اینترفیس‌های شبکه")
	interfaces, err := net.Interfaces()
	if err != nil {
		check.Status = model.Fail
		check.Summary = text("Could not enumerate network interfaces.", "فهرست اینترفیس‌های شبکه خوانده نشد.")
		check.Details = []string{env.detail("%v", err)}
		return check
	}
	active := 0
	addresses := 0
	linkLocal := 0
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		if len(addrs) == 0 && iface.Flags&net.FlagUp == 0 {
			continue
		}
		active++
		var rendered []string
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil {
				continue
			}
			if ip.IsGlobalUnicast() {
				addresses++
				rendered = append(rendered, redact.IP(ip, env.ShowIdentifiers))
			} else if ip.IsLinkLocalUnicast() {
				linkLocal++
				rendered = append(rendered, "link-local "+redact.IP(ip, env.ShowIdentifiers))
			}
		}
		if len(rendered) == 0 {
			rendered = []string{"no global address"}
		}
		check.Details = append(check.Details, env.detail("%s: mtu=%d, state=%s, addresses=%s", iface.Name, iface.MTU, ifaceState(iface.Flags), strings.Join(rendered, ", ")))
	}
	if active == 0 || (addresses == 0 && linkLocal == 0) {
		check.Status = model.Fail
		check.Summary = text("No active non-loopback interface with a usable address was found.", "اینترفیس فعالی با آدرس قابل استفاده پیدا نشد.")
		return check
	}
	if addresses == 0 {
		check.Status = model.Warn
		check.Summary = text("Only link-local addresses were found; this is common in containers and isolated networks.", "فقط آدرس link-local پیدا شد؛ این حالت در container و شبکه‌های ایزوله رایج است.")
		return check
	}
	check.Status = model.Pass
	check.Summary = text(fmt.Sprintf("%d active interface(s), %d global address(es).", active, addresses), fmt.Sprintf("%d اینترفیس فعال و %d آدرس global شناسایی شد.", active, addresses))
	return check
}

func ifaceState(flags net.Flags) string {
	if flags&net.FlagUp != 0 {
		return "up"
	}
	return "down"
}

type routeState struct {
	IPv4   bool
	IPv6   bool
	Device string
	MTU    int
}

func parseIPRoute(content string) (bool, string, int, string) {
	present := false
	device := ""
	gateway := ""
	mtu := 0
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] != "default" {
			continue
		}
		present = true
		for i := 0; i < len(fields)-1; i++ {
			switch fields[i] {
			case "dev":
				device = fields[i+1]
			case "via":
				gateway = fields[i+1]
			case "mtu":
				mtu, _ = strconv.Atoi(fields[i+1])
			}
		}
		if device != "" {
			break
		}
	}
	return present, device, mtu, gateway
}

func detectRoutes(ctx context.Context, env *Env) routeState {
	state := routeState{}
	if _, err := env.Runner.LookPath("ip"); err == nil {
		ctx, cancel := withTimeout(ctx, env)
		defer cancel()
		if stdout, _, err := env.run(ctx, "ip", "-4", "route", "show", "default"); err == nil {
			state.IPv4, state.Device, state.MTU, _ = parseIPRoute(stdout)
		}
		if stdout, _, err := env.run(ctx, "ip", "-6", "route", "show", "default"); err == nil {
			present, _, _, _ := parseIPRoute(stdout)
			state.IPv6 = present
		}
		return state
	}
	// Minimal fallback for systems without iproute2.
	if content, err := env.read("/proc/net/route"); err == nil {
		for _, line := range strings.Split(string(content), "\n")[1:] {
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[1] == "00000000" {
				state.IPv4 = true
				state.Device = fields[0]
				break
			}
		}
	}
	return state
}

func checkRoute(ctx context.Context, env *Env) model.Check {
	check := baseCheck("route", "Default route", "مسیر پیش‌فرض")
	state := detectRoutes(ctx, env)
	if state.Device != "" {
		check.Details = append(check.Details, env.detail("Default interface: %s", state.Device))
	}
	check.Details = append(check.Details, env.detail("IPv4 default route: %t", state.IPv4))
	check.Details = append(check.Details, env.detail("IPv6 default route: %t", state.IPv6))
	if !state.IPv4 {
		check.Status = model.Fail
		check.Summary = text("No IPv4 default route was found.", "مسیر پیش‌فرض IPv4 پیدا نشد.")
		return check
	}
	check.Status = model.Pass
	check.Summary = text("An IPv4 default route is present.", "مسیر پیش‌فرض IPv4 وجود دارد.")
	return check
}

func parseResolvConf(content string) []string {
	var servers []string
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			servers = append(servers, fields[1])
		}
	}
	return servers
}

func checkDNS(ctx context.Context, env *Env) model.Check {
	check := baseCheck("dns", "DNS resolution", "تفکیک نام DNS")
	servers := []string{}
	if content, err := env.read("/etc/resolv.conf"); err == nil {
		servers = parseResolvConf(string(content))
	}
	check.Details = append(check.Details, env.detail("Configured DNS servers: %d", len(servers)))
	ctx, cancel := withTimeout(ctx, env)
	defer cancel()
	resolver := net.DefaultResolver
	for _, host := range []string{"github.com", "cloudflare.com"} {
		if _, err := resolver.LookupHost(ctx, host); err == nil {
			check.Status = model.Pass
			check.Summary = text("DNS resolution works.", "تفکیک نام DNS به‌درستی کار می‌کند.")
			check.Details = append(check.Details, env.detail("Resolved %s successfully.", host))
			return check
		} else {
			check.Details = append(check.Details, env.detail("Lookup %s failed: %v", host, err))
		}
	}
	check.Status = model.Fail
	check.Summary = text("DNS resolution failed for all test hosts.", "تفکیک نام DNS برای همه میزبان‌های آزمایشی ناموفق بود.")
	return check
}

func checkConnectivity(ctx context.Context, env *Env) model.Check {
	check := baseCheck("connectivity", "Internet connectivity", "اتصال اینترنت")
	ipv4OK := false
	for _, address := range []string{"1.1.1.1:443", "8.8.8.8:53"} {
		ctx, cancel := withTimeout(ctx, env)
		conn, err := env.dial(ctx, "tcp", address)
		cancel()
		if err == nil {
			_ = conn.Close()
			ipv4OK = true
			check.Details = append(check.Details, env.detail("IPv4 TCP connectivity succeeded via %s.", address))
			break
		}
		check.Details = append(check.Details, env.detail("IPv4 test via %s failed: %v", address, err))
	}
	ipv6OK := false
	ctx, cancel := withTimeout(ctx, env)
	conn, err := env.dial(ctx, "tcp", "[2606:4700:4700::1111]:443")
	cancel()
	if err == nil {
		_ = conn.Close()
		ipv6OK = true
		check.Details = append(check.Details, env.detail("IPv6 TCP connectivity succeeded."))
	} else {
		check.Details = append(check.Details, env.detail("IPv6 is unavailable or blocked: %v", err))
	}
	if !ipv4OK {
		check.Status = model.Fail
		check.Summary = text("No working IPv4 Internet connection was detected.", "اتصال اینترنت IPv4 برقرار نیست.")
		return check
	}
	check.Status = model.Pass
	if ipv6OK {
		check.Summary = text("IPv4 and IPv6 Internet connectivity work.", "اتصال اینترنت IPv4 و IPv6 برقرار است.")
	} else {
		check.Summary = text("IPv4 Internet works; IPv6 is unavailable.", "اینترنت IPv4 برقرار است؛ IPv6 در دسترس نیست.")
	}
	return check
}

func checkMTU(ctx context.Context, env *Env) model.Check {
	check := baseCheck("mtu", "Path MTU", "MTU مسیر")
	state := detectRoutes(ctx, env)
	if state.Device == "" {
		check.Status = model.Skip
		check.Summary = text("The default interface could not be determined.", "اینترفیس پیش‌فرض مشخص نشد.")
		return check
	}
	iface, err := net.InterfaceByName(state.Device)
	if err != nil {
		check.Status = model.Skip
		check.Summary = text("The default interface MTU could not be read.", "MTU اینترفیس پیش‌فرض خوانده نشد.")
		return check
	}
	mtu := iface.MTU
	if state.MTU > 0 {
		mtu = state.MTU
	}
	check.Details = []string{
		env.detail("Interface: %s", state.Device),
		env.detail("MTU: %d", mtu),
		env.detail("Typical Ethernet MTU is 1500; tunnels often use 1420, 1380 or 1280."),
	}
	if mtu == 1500 {
		check.Status = model.Pass
		check.Summary = text("The default interface uses the standard 1500-byte MTU.", "اینترفیس پیش‌فرض از MTU استاندارد 1500 استفاده می‌کند.")
		return check
	}
	check.Status = model.Warn
	check.Summary = text(fmt.Sprintf("MTU is %d; verify path MTU before changing VPN tunnel settings.", mtu), fmt.Sprintf("MTU برابر %d است؛ پیش از تغییر تنظیمات تانل، path MTU را بررسی کنید.", mtu))
	return check
}

func sortedPorts(ports map[int]bool) []int {
	result := make([]int, 0, len(ports))
	for port := range ports {
		result = append(result, port)
	}
	sort.Ints(result)
	return result
}
