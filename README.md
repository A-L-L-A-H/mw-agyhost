# mw-agyhost

AGY Host Assistant: a local-first Windows tray companion, daemon, CLI, and local mesh hub.

> Status: Phase 0 foundation. Not yet feature-complete.

## Binaries

- `agy-host.exe` — tray + popover + local webhost UI
- `agy-hostd.exe` — per-user daemon
- `agy-hostctl.exe` — diagnostics and control CLI
- `agy-host-elevated.exe` — optional narrow UAC broker

## Safety posture

Local-first, read-only by default, no free-form shell execution from AI, audited mutations, and a Kill Switch.

## Build

```powershell
$env:CGO_ENABLED = '0'
go build ./...
go test ./...
```
