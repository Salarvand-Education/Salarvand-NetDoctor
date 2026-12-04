# Changelog

## v0.1.0 - 2026-12-04

Initial diagnostic MVP:

- Read-only OS, resource, clock, interface, route, DNS, connectivity, MTU,
  SSH, firewall, BBR, listening-port, Docker, and VPN-panel checks.
- English, Persian, and JSON output with IP/hostname redaction by default.
- Explicit BBR, NTP, and active-UFW SSH-allow remediations.
- Root-only backup manifests and rollback support.
- Static Linux `amd64`, `arm64`, and `armv7` release builds.
- Unit tests, race-testable package boundaries, CI, and checksum-verifying
  installer.