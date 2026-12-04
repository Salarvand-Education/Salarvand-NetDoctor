package redact

import (
	"net"
	"strings"
	"testing"
)

func TestTextRedactsIPv4(t *testing.T) {
	input := "server 8.8.8.8 and 1.1.1.1/32, not 999.999.1.1"
	output := Text(input, false)
	if strings.Contains(output, "8.8.8.8") || strings.Contains(output, "1.1.1.1") {
		t.Fatalf("IP was not redacted: %s", output)
	}
	if !strings.Contains(output, "<ipv4>") {
		t.Fatalf("missing placeholder: %s", output)
	}
	if !strings.Contains(output, "999.999.1.1") {
		t.Fatalf("invalid IP should remain untouched: %s", output)
	}
}

func TestTextRedactsIPv6(t *testing.T) {
	input := "dial tcp [2606:4700:4700::1111]:443: connect: network is unreachable"
	output := Text(input, false)
	if strings.Contains(output, "2606:4700") {
		t.Fatalf("IPv6 was not redacted: %s", output)
	}
	if !strings.Contains(output, "[<ipv6>]:443") {
		t.Fatalf("unexpected IPv6 rendering: %s", output)
	}
}

func TestTextRedactsAdjacentAddresses(t *testing.T) {
	output := Text("8.8.8.8 1.1.1.1", false)
	if strings.Count(output, "<ipv4>") != 2 {
		t.Fatalf("expected two placeholders: %s", output)
	}
}

func TestShowIdentifiers(t *testing.T) {
	input := "server 8.8.8.8"
	if Text(input, true) != input {
		t.Fatal("showIdentifiers must preserve input")
	}
}

func TestIP(t *testing.T) {
	if IP(net.ParseIP("192.0.2.1"), false) != "<ipv4>" {
		t.Fatal("IPv4 placeholder mismatch")
	}
	if IP(net.ParseIP("2001:db8::1"), false) != "<ipv6>" {
		t.Fatal("IPv6 placeholder mismatch")
	}
}
