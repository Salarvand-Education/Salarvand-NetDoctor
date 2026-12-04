# Contributing to Salarvand NetDoctor

Thank you for helping make VPN/server operations safer.

## Principles

1. **Checks are read-only.** A check must never change firewall, SSH, sysctl,
   packages, services, or panel configuration.
2. **Fixes are explicit and reversible.** Every fix needs a clear prompt, a
   backup manifest, and a tested rollback action. Never change SSH or firewall
   state in a way that can lock the administrator out.
3. **Reports are shareable.** IP addresses and hostnames are redacted by
   default. Do not add tokens, private keys, panel credentials, or environment
   variables to output.
4. **English and Persian are first-class.** Every user-facing summary should
   have a professional translation.

## Development

```bash
git clone https://github.com/Salarvand-Education/Salarvand-NetDoctor.git
cd Salarvand-NetDoctor
go test ./...
go vet ./...
go run ./cmd/netdoctor check --lang en
```

## Adding a check

- Add a `Definition` to `internal/checks/checks.go`.
- Keep command execution behind `runner.Runner`.
- Put parsing logic in small functions with table-driven tests.
- Return `info`/`skip` when a capability is absent; do not treat optional VPN
  panels as failures.
- If a remediation is safe and deterministic, add it to `internal/fix` with a
  rollback test.

## Pull requests

- Keep changes focused.
- Include tests for parsers and fixes.
- Run `gofmt`, `go test ./...`, and `go vet ./...`.
- Explain any new command, file, or network access in the PR description.