# mw-agyhost

**Local-first Windows agentic host** — a tray companion, a per-user daemon, a diagnostics CLI, and a local mesh hub.

> Status: Phase 0 foundation. Feature-complete per the Grand Plan is still in progress; see [docs/USER-GUIDE.md](docs/USER-GUIDE.md) and [AGY-Host-Assistant-Grand-Plan.md](AGY-Host-Assistant-Grand-Plan.md).

## Install

### Option 1 — Download a release (recommended)

Grab the latest from [GitHub Releases](https://github.com/A-L-L-A-H/mw-agyhost/releases/latest):

| File | Contents |
|---|---|
| `mw-agyhost_<version>_windows_amd64.zip` | all four binaries, amd64 |
| `mw-agyhost_<version>_windows_arm64.zip` | all four binaries, arm64 |
| `mw-agyhost-setup-<version>-windows-amd64.exe` | per-user installer (when signing cert is available) |
| `checksums.txt` | SHA256 for every asset |
| `checksums.txt.sigstore.json` | keyless cosign signature of the checksum file |
| `*.cdx.json`, `*.spdx.json` | SBOMs (CycloneDX + SPDX) |

Verify before running:

```powershell
# Compare against the line for your file in checksums.txt
Get-FileHash -Algorithm SHA256 .\mw-agyhost_<version>_windows_amd64.zip
```

### Option 2 — Installer (per-user)

The installer is HKCU-only: it installs under `%LOCALAPPDATA%\Programs\A-L-L-A-H`, creates user-level Start Menu and optional desktop shortcuts, registers **no** service and **no** Run key. Signing is mandatory — if the certificate is unavailable for a release, no installer is published for that release.

### Option 3 — Build from source

```powershell
$env:CGO_ENABLED = '0'
go build ./...
go test ./...
```

## Binaries

- `agy-host.exe` — tray + popover + local webhost UI
- `agy-hostd.exe` — per-user daemon
- `agy-hostctl.exe` — diagnostics and control CLI
- `agy-host-elevated.exe` — optional narrow UAC broker (**scaffold**; not registered as a service or Run entry)

## Safety posture

Local-first, read-only by default, no free-form shell execution from AI, audited mutations, and a Kill Switch.

## Release pipeline

```text
dev push → CI green → promote-dev-to-main → main push → release.yml
→ release-please (auto-merge) → tag vX.Y.Z → goreleaser → assets
```

Every commit promoted to `main` produces a new GitHub Release with binaries, checksums, sigstore signature and SBOMs — no manual approval step.

## License

See repository license terms.
