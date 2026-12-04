# Salarvand NetDoctor

[![CI](https://github.com/Salarvand-Education/Salarvand-NetDoctor/actions/workflows/ci.yml/badge.svg)](https://github.com/Salarvand-Education/Salarvand-NetDoctor/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

**Safe, read-only-first diagnostics for Linux VPN servers.**

NetDoctor helps you understand SSH, firewall, DNS, IPv6, MTU, BBR, listening
ports, Docker, and common VPN panels without running an opaque "optimizer"
script. It is designed for Debian/Ubuntu servers running Marzban, x-ui,
Hiddify, WireGuard, OpenVPN, or a plain Linux VPN setup.

Reports are available in **English**, **Persian**, and **JSON**. IP addresses
and the local hostname are redacted by default so a report can be shared in an
issue or support chat.

> **Status:** v0.1.0 diagnostic MVP. The default `check` path is read-only.
> Fixes are a small, explicit set of reversible operations; they are never run
> unless you use `fix`, `check --fix`, or `--yes`.

## Why another server tool?

Many one-command VPN scripts mix diagnostics, package installation, firewall
changes, and SSH changes. NetDoctor separates inspection from mutation:

- **Inspect first:** `netdoctor check` does not change system state.
- **Redact by default:** safe to paste reports into GitHub issues.
- **Explain findings:** every result has a status and bilingual summary.
- **Fix conservatively:** only three low-risk remediations in the MVP.
- **Keep an exit path:** fixes create a root-only backup manifest and support
  `netdoctor rollback`.
- **No telemetry:** NetDoctor does not upload reports or contact a vendor API.

## Quick start

### Install a release

```bash
curl -fsSL https://raw.githubusercontent.com/Salarvand-Education/Salarvand-NetDoctor/main/install.sh -o /tmp/netdoctor-install.sh
less /tmp/netdoctor-install.sh
bash /tmp/netdoctor-install.sh
netdoctor check --lang en
```

The installer downloads the release archive and verifies its SHA-256 checksum
before installing `netdoctor`. It supports Linux `amd64`, `arm64`, and `armv7`.
Use `--version v0.1.0` for a pinned release or `--prefix "$HOME/.local/bin"`
for a user-local install.

### Build from source

```bash
git clone https://github.com/Salarvand-Education/Salarvand-NetDoctor.git
cd Salarvand-NetDoctor
go build -o netdoctor ./cmd/netdoctor
./netdoctor check --lang en
```

Or install with Go:

```bash
go install github.com/Salarvand-Education/Salarvand-NetDoctor/cmd/netdoctor@latest
```

## Usage

```bash
# Read-only checks, English (default command)
netdoctor check

# Persian output
netdoctor check --lang fa

# Machine-readable report
netdoctor check --json > report.json

# Save a text or JSON copy as well
netdoctor check --output netdoctor.txt
netdoctor check --json --output report.json

# Show real IP addresses and hostname (use only in a private context)
netdoctor check --show-identifiers

# List available remediations
netdoctor list-fixes --lang fa
```

### Exit codes

| Code | Meaning |
|---|---|
| `0` | Command completed; no failed checks (warnings are allowed) |
| `1` | Command, rendering, fix, or rollback error |
| `2` | At least one diagnostic check failed |

This makes NetDoctor suitable for monitoring scripts:

```bash
if netdoctor check --json > /var/tmp/netdoctor.json; then
    echo "No failed checks"
else
    rc=$?
    echo "NetDoctor status: $rc"
fi
```

## What the MVP checks

| ID | Area | What it reports |
|---|---|---|
| `os` | Operating system | Debian/Ubuntu support, kernel, architecture |
| `resources` | Capacity | Load average, memory use, root disk use, CPUs |
| `time` | Clock | systemd NTP synchronization |
| `interfaces` | Network | Active interfaces, MTU, global and link-local addresses |
| `route` | Routing | IPv4/IPv6 default routes and default interface |
| `dns` | Name resolution | Configured resolver count and test lookups |
| `connectivity` | Internet | IPv4 TCP connectivity and IPv6 availability |
| `mtu` | Tunnel readiness | Interface/route MTU and tunnel MTU guidance |
| `ssh` | SSH | Effective ports, service name, root/password authentication |
| `firewall` | Host firewall | UFW state and SSH allow/limit rules; nftables presence |
| `bbr` | Congestion control | Current/available algorithms and default qdisc |
| `ports` | Listening services | TCP/UDP ports and labels for common VPN services |
| `vpn-services` | VPN software | Docker, Marzban, x-ui, Hiddify, WireGuard, OpenVPN |

Optional software is reported as `info`, not as a failure. For example, a
server without Marzban is not "broken".

## Fixes and rollback

The fix engine is intentionally narrow. It does **not** install packages,
enable UFW, reset firewall rules, restart SSH, disable root login, or change
SSH ports.

| Fix | Action | Rollback |
|---|---|---|
| `bbr` | Writes `/etc/sysctl.d/99-salarvand-netdoctor.conf`, applies `fq` + `bbr`, verifies the active algorithm | Restores the prior sysctl values and prior config file |
| `time-sync` | Runs `timedatectl set-ntp true` | Restores the previous NTP setting |
| `ssh-firewall` | Adds `allow` rules for detected SSH ports **only when UFW is already active** | Deletes only the rules added by NetDoctor |

```bash
# Discover and offer the relevant fixes, with a confirmation per fix
sudo netdoctor fix

# Restrict the operation to one fix
sudo netdoctor fix --only bbr

# Run checks, apply needed fixes, then print a fresh report
sudo netdoctor check --fix

# Automation: explicit non-interactive consent
sudo netdoctor check --fix --yes --json > report.json

# Roll back the latest backup, or a selected backup ID
sudo netdoctor rollback
sudo netdoctor rollback 20261204-013000
```

Backups and `manifest.json` files are stored under:

```text
/var/lib/salarvand-netdoctor/backups/
```

The backup directory is root-only. A `file` action stores the previous file
contents; a `file-create` action records a newly created file so rollback can
remove it. Keep provider console access available when changing firewall or
SSH-related settings.

## Privacy and network behavior

- IP addresses and the local hostname are replaced with `<ipv4>`, `<ipv6>`, and
  `<host>` unless `--show-identifiers` is set.
- Reports are printed locally; NetDoctor has no telemetry or upload endpoint.
- DNS checks ask the system resolver to resolve `github.com` and
  `cloudflare.com`.
- Connectivity checks open TCP connections to `1.1.1.1:443`, `8.8.8.8:53`, and
  `[2606:4700:4700::1111]:443`.
- Review JSON before sharing, especially when using `--show-identifiers`.

## Development

```bash
gofmt -w .
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

The code is split into small packages:

- `internal/checks`: read-only diagnostic definitions and parsers
- `internal/fix`: explicit remediations, backup manifests, and rollback
- `internal/report`: bilingual text and JSON rendering
- `internal/redact`: network identifier redaction
- `internal/runner`: OS command boundary for testability
- `internal/cli`: commands, flags, exit codes, and panic isolation

Pull requests should include tests and preserve the read-only/fix boundary.
See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

## Roadmap

- Additional WireGuard/OpenVPN handshake and interface checks
- More panel-aware diagnostics without reading credentials
- Configurable check selection and machine-readable schemas
- Signed release artifacts and package-manager distribution
- More conservative remediations with real-server integration tests

## فارسی

**سالاروند نت‌داکتر** یک ابزار متن‌باز برای عیب‌یابی امن سرورهای لینوکسی و
VPN است. دستور پیش‌فرض فقط وضعیت سرور را بررسی می‌کند و تغییری در SSH،
فایروال، DNS یا تنظیمات کرنل ایجاد نمی‌کند.

```bash
netdoctor check --lang fa
netdoctor check --json --output report.json
sudo netdoctor fix
sudo netdoctor rollback
```

در گزارش‌های متنی و JSON، آدرس‌های IP و نام میزبان به‌صورت پیش‌فرض پنهان
می‌شوند. برای دیدن مقادیر واقعی فقط در محیط خصوصی از
`--show-identifiers` استفاده کنید.

اصلاح‌های نسخه اول محدود به فعال‌سازی BBR، فعال‌سازی NTP و افزودن قاعده
SSH به UFWِ از پیش فعال هستند. پیش از هر تغییر تأیید گرفته می‌شود و امکان
بازگشت با `netdoctor rollback` وجود دارد. هیچ اصلاحی به‌تنهایی UFW را فعال
یا بازنشانی نمی‌کند و سرویس SSH را restart نمی‌کند.

## License

MIT. See [LICENSE](LICENSE).