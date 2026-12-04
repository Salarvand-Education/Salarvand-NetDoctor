# Security Policy

## Reporting a vulnerability

Please do not open a public issue for a vulnerability that could expose server
credentials or cause remote lockout. Contact the maintainers privately through
GitHub security advisories for this repository.

## Safety model

- Diagnostics are read-only by default.
- Reports redact IP addresses and hostnames unless `--show-identifiers` is set.
- Fixes require root and explicit confirmation unless `--yes` is supplied.
- Fixes write a manifest under `/var/lib/salarvand-netdoctor/backups`.
- `netdoctor rollback` reverses file, sysctl, UFW allow, and NTP changes made
  by the tool.
- The tool does not collect telemetry and does not send reports anywhere.
- Network checks contact public test endpoints (`github.com`,
  `cloudflare.com`, `1.1.1.1`, `8.8.8.8`, and an IPv6 Cloudflare address).

Always review scripts and release checksums before running them on production
servers. Keep an out-of-band provider console available when changing SSH or
firewall settings.