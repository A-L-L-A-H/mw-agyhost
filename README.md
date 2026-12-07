# AGY Host Assistant

![AGY Host Assistant banner](assets/branding/banner.svg)

A local-first Windows tray companion for understanding and safely maintaining your PC and the local AI tooling ecosystem around it.

[![Release](https://img.shields.io/github/v/release/A-L-L-A-H/mw-agyhost?sort=semver)](https://github.com/A-L-L-A-H/mw-agyhost/releases)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go)](https://go.dev/)
[![Windows](https://img.shields.io/badge/Windows-10%2F11-0078D6?logo=windows)](https://www.microsoft.com/windows)
[![CI](https://img.shields.io/github/actions/workflow/status/A-L-L-A-H/mw-agyhost/ci.yml?branch=main&label=CI)](https://github.com/A-L-L-A-H/mw-agyhost/actions/workflows/ci.yml)

> **Status: Phase 0 foundation, actively developing.** The safety model, discovery radar, report generator, approval policy engine, kill-switch approval flow, and approval decision UI are implemented and tested. A small number of surfaces are intentionally minimal — see [Known limitations](#-known-limitations).

---

## What it does

| Capability | Detail |
|---|---|
| **Native Windows tray** | Win32 `Shell_NotifyIconW`, taskbar-restart recovery, per-status GDI icons, seven menu actions, left-click opens Chat |
| **Local chat** | Loopback-only streaming chat against Magpie (`127.0.0.1:3425`), Ollama, or LM Studio, with a live model picker filled from `/api/chat/models` |
| **Discovery radar** | Probes Magpie, TaskOS, Ollama, LM Studio on fixed loopback ports; reports port, version, PID, and warnings |
| **Approval decision UI** | Cards per pending request with tier, action, requested state, rollback ID, plan hash, expiry, Approve/Defer, and typed `CONFIRM` |
| **Kill-switch approval flow** | Two-step: request a signed Tier 2 plan, then approve it with a typed `CONFIRM`. Boolean-only requests are rejected |
| **Daily reports** | Nine-section markdown report rendered as cards, with copy, Markdown download, and refresh |
| **Encrypted evidence path** | Ed25519-signed plans, nonce replay store with durable persistence, hash-linked audit chain with an in-repo verifier |
| **Notifications** | Audit-logged only — no Windows toast is raised in this build |

---

## Install

### Download a release

Grab the archive for your architecture from [GitHub Releases](https://github.com/A-L-L-A-H/mw-agyhost/releases/latest):

| Asset | Contents |
|---|---|
| `mw-agyhost_<version>_windows_amd64.zip` | All four binaries, amd64 |
| `mw-agyhost_<version>_windows_arm64.zip` | All four binaries, arm64 |
| `checksums.txt` | SHA-256 for every asset |
| `checksums.txt.sigstore.json` | Keyless cosign signature over the checksum file |
| `*.cdx.json`, `*.spdx.json` | CycloneDX and SPDX SBOMs per archive |

Verify before you run anything:

```powershell
# 1. Download both the archive and checksums.txt into the same folder.
# 2. Hash the archive.
Get-FileHash .\mw-agyhost_<version>_windows_amd64.zip -Algorithm SHA256

# 3. Compare the result to the matching line in checksums.txt.
Select-String -Path .\checksums.txt -Pattern "amd64.zip$"
```

<details>
<summary>Worked example — verified against v1.2.2 <code>checksums.txt</code> on 2026-12-07</summary>

```text
a983416c013ec40522dcb182bcd56e54a4091511207bed302462b319843b26af  mw-agyhost_1.2.2_windows_amd64.zip
f45e04b7efbb14b4b621fe010b776c88a5bd7fe930d15fff17bf0cba8ceaf57f  mw-agyhost_1.2.2_windows_arm64.zip
```

These values are pinned to **v1.2.2 only**. Always verify against the `checksums.txt` published with the release you actually download — never copy a hash out of this document.

</details>

Optionally confirm the signature with `cosign verify-blob`:

```powershell
cosign verify-blob `
  --bundle checksums.txt.sigstore.json `
  --certificate-identity-regexp 'https://github.com/A-L-L-A-H/mw-agyhost/.github/workflows/release.yml@refs/heads/main' `
  --certificate-oidc-issuer https://token.actions.githubusercontent.com `
  checksums.txt
```

### Installer

`deploy/inno/agyhost.iss` builds `mw-agyhost-setup-<version>-windows-amd64.exe` and `mw-agyhost-setup-<version>-windows-arm64.exe` in the release workflow. Both installers are per-user under `%LOCALAPPDATA%\Programs\A-L-L-A-H\AGY Host` with `PrivilegesRequired=lowest`. The release enforces: if `WINDOWS_SIGNING_PFX_B64` / `WINDOWS_SIGNING_PFX_PASSWORD` are absent, the installers are still compiled and validated but the sign/cosign/publish steps are skipped — an unsigned installer is never uploaded — and the run reports a `::warning::` instead of failing the release. All uploads use the immutable-gate preflight (no `--clobber`, hash-compare on re-execute).

### Build from source

```powershell
$env:CGO_ENABLED = '0'
go build ./...
go test ./...
```

Produce release-shaped binaries with `-trimpath -ldflags "-s -w -H=windowsgui"` for the tray app.

---

## Binaries

| Binary | Purpose | State |
|---|---|---|
| `agy-host.exe` | Tray icon, context menu, embedded loopback WebHost | Shipped |
| `agy-hostd.exe` | Per-user daemon: radar, scheduler, reports, audit | Shipped |
| `agy-hostctl.exe` | `doctor` (config + audit-chain check) and `mcp` capability listing | Shipped |

---

## Architecture

```text
                    ┌──────────────────────────────────┐
                    │  agy-host.exe                    │
                    │  ├── Win32 tray + context menu   │
                    │  └── WebHost 127.0.0.1:<port>    │
                    │        /chat /integrations       │
                    │        /approvals /report        │
                    │        /settings /mesh           │
                    │        CSRF + same-origin gate   │
                    └───────────────┬──────────────────┘
                                    │ in-process wiring
                    ┌───────────────▼──────────────────┐
                    │  daemon subsystems               │
                    │  ├── discovery radar             │
                    │  ├── scheduler (cron, jitter)    │
                    │  ├── report generator            │
                    │  ├── approval policy engine      │
                    │  ├── durable nonce replay store  │
                    │  └── hash-linked audit chain     │
                    └───────────────┬──────────────────┘
                                    │ loopback HTTP only
        ┌───────────────────────────┼───────────────────────────┐
        ▼                           ▼                           ▼
   Magpie :3425               TaskOS :4550               Ollama :11434
                                                       LM Studio :1234
```

The tray process hosts the UI and the daemon subsystems. The named-pipe split between `agy-host.exe` and `agy-hostd.exe` is scaffolded (`internal/ipc`) but not live, so there is no privilege boundary between tray and daemon yet.

### Where data lives

`%LOCALAPPDATA%\agy-host\`:

```text
config\config.json     configuration, schema v2 (fail-closed on load)
audit\                 hash-linked JSONL audit trail
state\                 discovery state + replay.json nonce store
reports\               generated YYYY-MM-DD reports
quarantine\            rollback manifests
logs\                  rotating logs
agy-host.db            local SQLite: approval/job history
```

Created on first run by `config.Migrate()`.

---

## Safety model

### Tiers

| Tier | Examples | Behaviour |
|---|---|---|
| **0 — Silent read-only** | scan, status, inventory, dry-run, hashing | Auto-approved, no UI |
| **1 — Notify** | app-owned cache/config | Recorded, no prompt |
| **2 — Explicit confirm** | temp cleanup to Recycle Bin, service restart, **kill switch** | Signed plan + typed `CONFIRM` |
| **3 — Admin + typed confirm** | registry writes, service/task change, self-update | Requires admin **and** the literal string `CONFIRM` |
| **4 — Never automatable** | boot/UEFI, drivers, Defender/firewall, credentials, ACL takeover | Permanently blocked |

### Invariants

- No wildcard deletion; no symlink, junction, or reparse-point traversal.
- No deletion from profile roots (Desktop, Documents, Downloads, cloud-sync folders).
- Mutations go to the Recycle Bin or versioned quarantine, never hard-delete.
- Batch caps: 500 files / 2 GiB per operation.
- Ambiguous path, ACL, ownership, or mount state → fail closed.
- The assistant emits structured capability proposals; it never hands free-form shell to a model.
- Approval evidence is Ed25519-signed and bound to the specific plan, requested state, and typed confirmation.
- A failed apply leaves the nonce consumed and returns an error — the caller cannot retry into a different outcome.

### Kill switch

Toggling it is a **Tier 2** action and runs in two steps:

1. **Request** — the settings page posts the desired state and receives a signed plan with an ID, plan hash, and expiry.
2. **Approve** — you type the literal string `CONFIRM` and apply. The server verifies the plan, requested state, nonce, and confirmation, then persists the change and clears the replay entry.

A bare `{active: true}` request with no plan is rejected. If the replay store is corrupt or unwritable, the endpoint returns a 5xx rather than pretending the request was a replay.

### Audit chain

`audit\audit.jsonl` is append-only and hash-linked: each entry includes the previous entry's hash. `AuditLog.Verify()` recomputes the entire chain, and `Append` refuses to extend a chain that fails verification — so a tampered log is detected rather than silently accepted. `agy-hostctl doctor` runs the verifier and exits non-zero with the failing line number.

---

## Configuration

`%LOCALAPPDATA%\agy-host\config\config.json`, schema version 2.

```json
{
  "version": 2,
  "host":       { "data_dir": "", "log_dir": "", "ui": "tray+webhost" },
  "discovery":  { "enabled": true, "interval": "5m", "allow_loopback_only": true },
  "chat":       { "default_provider": "magpie", "loopback_only": true },
  "reporting":  { "enabled": true, "local_time": "08:00", "schedule": "08:00" },
  "safety": {
    "default_tier": 0, "safety_tier": 0,
    "kill_switch": false, "allow_mutations": false,
    "egress": "deny", "telemetry": false
  }
}
```

`normalize()` runs on every load and **overrides** unsafe values rather than trusting them: tier is forced to 0, egress to `deny`, mutations to `false`, kill switch to `false`, telemetry to `false`, and discovery/chat to loopback-only. A hand-edited config that tries to widen any of these is narrowed back on the next start.

---

## Chat

- Streams the reply from the configured loopback provider token by token and can be cancelled mid-flight.
- The model picker is populated from the provider catalogue (`/api/chat/models`); providers that expose no catalogue fall back to their configured default.
- Non-loopback base URLs are rejected outright; HTTPS, userinfo, query strings, and fragments are refused.
- Sensitive paths and tokens are redacted before the prompt leaves the process.

---

## Discovery radar

Runs at startup, every `discovery.interval`, on resume/network change, and on demand.

| Target | Port | Probe |
|---|---|---|
| Magpie | 3425 | `GET /`, `GET /v1/models`, `GET /v1/magpie/mcp` |
| TaskOS | 4550 | `GET /healthz`, `/.well-known/mw-capabilities`, `/api/snapshot` |
| Ollama | 11434 | `GET /api/tags` |
| LM Studio | 1234 | `GET /v1/models` |

Warnings surfaced include: a provider bound to a non-loopback address, TaskOS port mismatch or stale PID, and a Run key present without a corresponding scheduled task.

The integrations page renders name, status, port, and version per service. A polish batch adding latency, TaskOS facts, and refresh controls follows in the next release.

---

## Approvals

Every mutation request carries a signed dry-run plan. The approvals page lists pending requests as cards showing:

- the action and its **tier badge**
- the **requested state**
- the **rollback ID** and **plan hash**
- the **expiry** time
- **Approve** and **Defer** buttons

Approving requires typing `CONFIRM`. A wrong value is refused without consuming the nonce. Decisions post to `/api/approvals/decision` with the plan's nonce, and every decision is written to the audit chain.

Enforced semantics: nothing is auto-granted; a Tier 3 request without admin plus the literal `CONFIRM` is refused; an expired request cannot be approved; a replayed nonce is rejected across restarts.

---

## Daily reports

A nine-section markdown report is generated locally on schedule and saved to `reports\YYYY-MM-DD.md`:

1. Header / posture
2. Host health
3. Local services
4. TaskOS digest
5. Swarm / agent status
6. Maintenance / quarantine
7. Safety / approvals
8. AI usage (redacted)
9. Next best action

The schedule is a cron expression with up to 30 minutes of jitter. The report page splits the markdown into collapsible cards with a table of contents, syntax-highlighted code blocks, expand/collapse controls, and a collapsed raw-markdown fallback, plus Copy report, Download Markdown, and Refresh. If the machine is off at the scheduled time, no report is generated retroactively.

---

## Notifications

Native Windows notifications are implemented with a message-only window and `Shell_NotifyIconW` balloon tips. The host notifies on a ready daily report, a pending approval, and a kill-switch state change; each send is recorded in the audit log. If the notification subsystem is unavailable, the host degrades gracefully and the tray/text UI remains the reliable cue.

---

## Accessibility and theming

Implemented: semantic landmarks, `aria-live` regions on chat output, reports, the approval queue, and kill-switch feedback; `aria-label` on every control; visible `:focus-visible` outlines; a `.visually-hidden` utility; roles on status messages; and a legible default contrast ratio.

Implemented: per-status icon silhouettes and approval-count badges on the tray, system/light/dark theme preferences applied immediately, `forced-colors` handling, and `prefers-reduced-motion` overrides in addition to the semantic landmarks, `aria-live` regions, labelled controls, visible focus outlines, and contrast work listed above.

---

## Known limitations

| # | Limitation | Workaround |
|---|---|---|
| 1 | Windows notification delivery depends on the local notification subsystem | Watch the tray icon / open the page |
| 2 | Chat history stores metadata only; no cancel-all control | Send a new message or use Stop; keep your own notes for conversation text |
| 3 | Named-pipe IPC is scaffold only; peer-SID check is a stub | Tray and daemon share one process, no privilege split |
| 4 | The published installer is unsigned | Verify `checksums.txt`, or install from the archive |
| 5 | Settings backend, quiet-hours, autostart, and update-channel controls are informational/disabled | Edit `config\config.json`; autostart is installer opt-in only — the app never writes a Run key |
| 6 | Tray status uses distinct silhouettes and tooltips | Hover for the text cue if needed |
| 7 | Theme supports system/light/dark, forced-colors, and reduced-motion | Choose under Settings → Theme |
| 8 | Doctor page is read-only; full chain verification needs the CLI | Run `agy-hostctl doctor` in a terminal |

---

## Release pipeline

```text
dev push → CI green → promote-dev-to-main → main push → release.yml
→ release-please (auto-merge) → tag vX.Y.Z → goreleaser → assets
```

Every commit promoted to `main` produces a release with archives, `checksums.txt`, a sigstore signature over the checksums, and SBOMs — no manual approval step. CI runs unit tests on Windows and Linux, the race detector, `go vet`, `gofmt`, adversarial and accessibility suites, determinism checks, `docker-validate`, and coverage gates (total ≥ 50 %, security ≥ 60 %, update ≥ 70 %).

The release workflow also builds `mw-agyhost-setup-<version>-windows-amd64.exe` (Inno Setup, per-user) and uploads it beside the archives. A separate `windows-installer-validate` gate compiles the script on every dev push so a broken installer blocks promotion instead of shipping unnoticed.

`CHANGELOG.md` is the authoritative release history; `docs/production-release-evidence.md` holds the verification trail.

---

## Documentation

| Document | Description |
|---|---|
| [User Guide](docs/USER-GUIDE.md) | Task-oriented end-user manual |
| [Architecture](docs/architecture/README.md) | System design and boundaries |
| [API](docs/api/README.md) | HTTP surface reference |
| [Deployment](docs/deployment/README.md) | Install, packaging, service mode |
| [Product](docs/product/README.md) | Vision and roadmap |
| [Production Release Evidence](docs/production-release-evidence.md) | Verification trail |
| [Changelog](CHANGELOG.md) | Release history |
| [Contributing](CONTRIBUTING.md) | Development workflow |
| [Security Policy](SECURITY.md) | Vulnerability reporting |

---

## Contributing

1. Keep changes local-first and safety-preserving — no remote defaults, no implicit egress.
2. Run `gofmt -l .`, `go vet ./...`, and `go test ./...` before opening a pull request.
3. Use Conventional Commits; the release pipeline reads them.
4. Never commit secrets, signing keys, tokens, or local state files.
5. Security-sensitive changes need adversarial tests that fail without the fix.

---

## License

See [LICENSE](LICENSE) for the terms that apply to this repository.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*

