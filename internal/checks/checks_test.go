package checks

import (
	"strings"
	"testing"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
)

func TestParseOSRelease(t *testing.T) {
	values := parseOSRelease(`
NAME="Debian GNU/Linux"
ID=debian
PRETTY_NAME="Debian GNU/Linux 13 (trixie)"
# comment
`)
	if values["ID"] != "debian" {
		t.Fatalf("ID = %q", values["ID"])
	}
	if values["PRETTY_NAME"] != "Debian GNU/Linux 13 (trixie)" {
		t.Fatalf("PRETTY_NAME = %q", values["PRETTY_NAME"])
	}
}

func TestParseMeminfo(t *testing.T) {
	values := parseMeminfo("MemTotal:        1024 kB\nMemAvailable:     256 kB\n")
	if values["MemTotal"] != 1024 || values["MemAvailable"] != 256 {
		t.Fatalf("unexpected meminfo: %#v", values)
	}
}

func TestParseIPRoute(t *testing.T) {
	present, device, mtu, gateway := parseIPRoute("default via 192.0.2.1 dev eth0 proto static mtu 1420\n")
	if !present || device != "eth0" || mtu != 1420 || gateway != "192.0.2.1" {
		t.Fatalf("unexpected route: %v %q %d %q", present, device, mtu, gateway)
	}
}

func TestParseResolvConf(t *testing.T) {
	servers := parseResolvConf("# comment\nnameserver 1.1.1.1\nnameserver 2606:4700:4700::1111\n")
	if len(servers) != 2 {
		t.Fatalf("servers = %#v", servers)
	}
}

func TestParseSSHDConfig(t *testing.T) {
	ports, options := parseSSHDConfig(`
#Port 2222
Port 22
Port 2222
PermitRootLogin no
PasswordAuthentication yes
`)
	if len(ports) != 2 || ports[0] != 22 || ports[1] != 2222 {
		t.Fatalf("ports = %#v", ports)
	}
	if options["permitrootlogin"] != "no" || options["passwordauthentication"] != "yes" {
		t.Fatalf("options = %#v", options)
	}
}

func TestUFWAllowsPort(t *testing.T) {
	status := "Status: active\n\n22/tcp ALLOW Anywhere\n443/tcp ALLOW Anywhere\n"
	limited := "Status: active\n22/tcp LIMIT Anywhere\n"
	if !UFWAllowsPort(status, 22) || !UFWAllowsPort(status, 443) || UFWAllowsPort(status, 2222) || !UFWAllowsPort(limited, 22) {
		t.Fatal("UFW rule matching failed")
	}
}

func TestParseProcNetPorts(t *testing.T) {
	tcp := `  sl  local_address rem_address   st
   0: 0100007F:1F90 00000000:0000 0A
   1: 0100007F:0016 00000000:0000 0A
   2: 0100007F:1F91 00000000:0000 01
`
	ports := parseProcNetPorts(tcp, true)
	if len(ports) != 2 || ports[0] != 22 || ports[1] != 8080 {
		t.Fatalf("ports = %#v", ports)
	}
	udp := `  sl  local_address rem_address   st
   0: 00000000:C350 00000000:0000 07
   1: 00000000:C351 00000000:0000 01
`
	ports = parseProcNetPorts(udp, false)
	if len(ports) != 1 || ports[0] != 50000 {
		t.Fatalf("udp ports = %#v", ports)
	}
}

func TestReportFixIDs(t *testing.T) {
	report := model.Report{Checks: []model.Check{
		{FixID: "bbr"},
		{FixID: "bbr"},
		{FixID: "time-sync"},
	}}
	ids := report.FixIDs()
	if len(ids) != 2 || ids[0] != "bbr" || ids[1] != "time-sync" {
		t.Fatalf("fix IDs = %#v", ids)
	}
}

func TestTextHelpers(t *testing.T) {
	if text("hello", "سلام").String("fa") != "سلام" {
		t.Fatal("Persian text selection failed")
	}
	if !strings.Contains(text("hello", "سلام").String("en"), "hello") {
		t.Fatal("English text selection failed")
	}
}
