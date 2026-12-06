# mw-agyhost — User Guide

This guide covers installing, running and troubleshooting mw-agyhost on Windows.
It describes what the product does **today** (Phase 0 foundation) and clearly marks
what is still under construction, so you are never surprised.

---

## 1. What it is

mw-agyhost is a local-first companion for an AI-assisted Windows workstation:

| Component | Role |
|---|---|
| `agy-host.exe` | Tray icon, popover, and the local web UI |
| `agy-hostd.exe` | Per-user background daemon (radar, reporting) |
| `agy-hostctl.exe` | Diagnostics and control CLI |
| `agy-host-elevated.exe` | Narrow UAC broker — **scaffold only**, not installed as a service |

Everything binds to loopback only. Nothing is sent anywhere unless you configure a provider.

---

## 2. Install

### 2.1 From a GitHub Release

1. Open [Releases](https://github.com/A-L-L-A-H/mw-agyhost/releases/latest).
2. Download the zip matching your CPU architecture (`amd64` for most PCs, `arm64` for Windows-on-ARM).
3. Verify the checksum — compare `Get-FileHash -Algorithm SHA256 <file>` with the entry in `checksums.txt`.
4. Extract anywhere per-user, e.g. `%LOCALAPPDATA%\Programs\A-L-L-A-H\AGY Host`.
5. Run `agy-host.exe`.

### 2.2 From the per-user installer

The installer is published when a signing certificate is available.

- Installs to `%LOCALAPPDATA%\Programs\A-L-L-A-H\AGY Host`
- Requires **no administrator rights** (`PrivilegesRequired=lowest`)
- Creates a Start Menu shortcut and an optional desktop shortcut
- Registers **no** Windows service and **no** Run key
- Supports silent install: `mw-agyhost-setup-<version>-windows-amd64.exe /VERYSILENT /SUPPRESSMSGBOXES`

If a release has no installer asset, use the zip (2.1). That is intentional: signing is mandatory.

### 2.3 From source

```powershell
$env:CGO_ENABLED = '0'
go build ./...
go test ./...
```

Requires Go 1.27.

---

## 3. First run

1. `agy-host.exe` starts the tray icon and the local web UI.
2. Open the UI from the tray menu ("Open dashboard").
3. The daemon begins a discovery scan of well-known local AI ports (Magpie 3425, TaskOS 4550, Ollama 11434, LM Studio 1234).
4. Review the **Integrations** page to see what was detected.

### Tray menu

The tray menu exposes real actions: open dashboard, run a discovery scan, view the daily report, open logs, and exit. Icons reflect daemon status.

---

## 4. The web UI

| Page | What it does |
|---|---|
| Chat | Talk to a configured local or remote model provider |
| Integrations | See detected local AI services and their status |
| Approvals | List pending approval requests (read-only today) |
| Report | View the generated daily digest |
| Settings | Configure paths, providers and preferences |
| Mesh | View local mesh peers |

> Approvals are currently **read-only** in the UI. Plan creation, quarantine execution and rollback are not yet wired end to end.

---

## 5. CLI essentials

```powershell
agy-hostctl doctor        # environment and configuration diagnostics
agy-hostctl discover      # run a discovery scan and print results
agy-hostctl report        # print today's report
agy-hostctl mcp           # print MCP capability metadata
agy-hostctl --help
```

---

## 6. Where files live

| Path | Content |
|---|---|
| `%LOCALAPPDATA%\agy-host\` | data directory (config, logs, audit, reports) |
| `%LOCALAPPDATA%\agy-host\logs\` | log files |
| `%LOCALAPPDATA%\agy-host\audit\` | hash-linked JSONL audit trail |

Uninstall does not delete your data directory.

---

## 7. Updating

Releases are produced automatically from every commit promoted to `main`. To update:

1. Download the newest zip (or installer) from Releases.
2. Replace the binaries (keep your data directory).
3. Restart `agy-host.exe`.

Uninstall the previous installer first if you switch between installer and zip.

---

## 8. Troubleshooting

**Tray icon missing** — check Task Manager for `agy-host.exe`; look in the notification-area overflow. Logs are in `%LOCALAPPDATA%\agy-host\logs`.

**Nothing detected in Integrations** — the services must be listening on loopback. Run `agy-hostctl discover` for details.

**Port already in use** — the web UI binds a local port; close the conflicting process or change the setting.

**Installer refuses to run** — verify the signature. Unsigned installers are never published.

---

## 9. Known gaps (roadmap)

These are tracked and not yet implemented:

- Named-pipe IPC with SID peer authentication; the daemon still runs inside the tray process
- Durable approvals, maintenance plans and quarantine/rollback execution
- Full host-health collectors and TaskOS digest in the daily report
- `agy-host-elevated` broker transport (currently a scaffold)
- Config-driven adapters and an MCP protocol server

---

## 10. Support

Open an issue at <https://github.com/A-L-L-A-H/mw-agyhost/issues> with your `agy-hostctl doctor` output.
