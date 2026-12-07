# AGY Host Assistant — User Guide

This guide describes what AGY Host Assistant **actually does in the current build**, verified against the shipped source. Where a feature is planned but not yet present, it says so rather than describing an aspiration. See [Known limitations](#known-limitations) for the full list.

---

## 1. Install

### From a release (recommended)

1. Go to [GitHub Releases](https://github.com/A-L-L-A-H/mw-agyhost/releases/latest) and download the archive for your architecture:
   - `mw-agyhost_<version>_windows_amd64.zip` (64-bit Intel/AMD)
   - `mw-agyhost_<version>_windows_arm64.zip` (ARM)
2. Download `checksums.txt` from the same release into the same folder.
3. Verify the archive before extracting it:

   ```powershell
   Get-FileHash .\mw-agyhost_<version>_windows_amd64.zip -Algorithm SHA256
   Select-String -Path .\checksums.txt -Pattern "amd64.zip$"
   ```

   The two hashes must match exactly. If they do not, delete the archive and re-download — do not run a mismatched binary.

4. Extract and run:

   ```powershell
   Expand-Archive .\mw-agyhost_<version>_windows_amd64.zip -DestinationPath $env:LOCALAPPDATA\agy-host
   & $env:LOCALAPPDATA\agy-host\agy-host.exe
   ```

### Installer

### Installer

The release workflow builds `mw-agyhost-setup-<version>-windows-amd64.exe` with Inno Setup (`deploy/inno/agyhost.iss`) and uploads it next to the archives. It is strictly per-user: installs to `%LOCALAPPDATA%\Programs\A-L-L-A-H\AGY Host`, creates a Start Menu shortcut plus an optional desktop shortcut, and registers no service and no Run key. The current release build is **unsigned**; verify `checksums.txt` before running it. If a release has no installer asset, install from the archive.

### From source

```powershell
$env:CGO_ENABLED = '0'
go build ./...
go test ./...
```

The four binaries land in the repository root. Only `agy-host.exe`, `agy-hostd.exe`, and `agy-hostctl.exe` are functional; `agy-host-elevated.exe` is a scaffold that prints a banner and exits.

---

## 2. First run

1. `agy-host.exe` places a **coloured dot in the system tray**.
2. The WebHost binds to `127.0.0.1` on an ephemeral port; the tray opens pages against it.
3. On first run the app creates `%LOCALAPPDATA%\agy-host\` with the folders it needs (`config\`, `state\`, `reports\`, `audit\`, `quarantine\`, `logs\`) and an SQLite database.
4. Default posture: **Tier 0 (read-only), egress denied, mutations disabled, kill switch off, telemetry off, loopback only.** A hand-edited config cannot widen any of these — unsafe values are forced back on every load. Run `agy-hostctl doctor` any time to confirm the config is intact.

### Tray icon colours

| Colour | Meaning |
|---|---|
| Green | Healthy — services reachable, nothing pending |
| Amber | Approval(s) pending — distinct ring-and-dot silhouette; a small badge shows the count |
| Red | Kill switch engaged — square-with-stop-bar silhouette, or a critical service down (triangle silhouette) |
| Grey | Unknown / starting |

**Accessibility note:** the tray states now use distinct silhouettes (solid disk, ring-with-dot, triangle, stop-bar square, hollow ring) rather than colour alone, and approvals add a count badge. The tooltip text ("AGY Host — Healthy", "AGY Host — N approval(s) pending", "AGY Host — Kill Switch Engaged") remains available as a text cue.

---

## 3. The tray

| Interaction | Result |
|---|---|
| **Left-click** | Opens the Chat page in your default browser |
| **Right-click** | Context menu |
| Menu → Chat | Chat page |
| Menu → Integrations | Local service status |
| Menu → Approvals | Pending approval queue |
| Menu → Report | Latest daily report |
| Menu → Settings | Settings page (kill switch + posture) |
| Menu → Doctor | Doctor page (`/doctor`) with a read-only local diagnostics summary |
| Menu → Quit | Stops the tray process |

If Explorer restarts (for example after a display-driver crash), the tray icon re-registers itself automatically.

---

## 4. Chat

The chat page sends your message to the configured local provider and shows the complete response.

- **Providers:** Magpie on `127.0.0.1:3425` by default; Ollama (`11434`) and LM Studio (`1234`) are also probed. Everything is loopback-only — a non-loopback base URL is rejected, as are HTTPS, embedded credentials, query strings, and fragments.
- **Model picker:** populated from the local `/api/chat/models` catalogue. If the catalogue is unavailable, the picker falls back to `Default local model`.
- **Streaming:** responses stream when the browser and provider support it; a **Stop** button cancels an in-flight generation. If streaming is unavailable, the full reply appears at once.
- **History:** one JSONL entry per conversation is saved at `%LOCALAPPDATA%\AGY Host\state\chat-history.jsonl` (max 50 sessions). Only metadata is stored — model, backend, port, timestamps and redacted endpoints, never message text. Use **New conversation** to start a fresh session, or **Delete** on a saved card to remove it.
- **Redaction:** sensitive local paths and tokens are stripped before the prompt leaves the process.

---

## 5. Integrations

The Integrations page shows one card per discovered local service with its **name, status badge, port, and version**, plus a warnings list.

What the radar checks, at startup, every 5 minutes by default, on network/resume events, and on demand:

| Target | Port | Probes |
|---|---|---|
| Magpie | 3425 | `GET /`, `/v1/models`, `/v1/magpie/mcp` |
| TaskOS | 4550 | `/healthz`, `/.well-known/mw-capabilities`, `/api/snapshot` |
| Ollama | 11434 | `/api/tags` |
| LM Studio | 1234 | `/v1/models` |

Warnings you may see:

- A provider is listening on a **non-loopback address** (for example `172.x.x.x:3425`) — anything on your network can reach it.
- TaskOS **port mismatch** or a **stale PID**.
- A **Run key without a matching scheduled task**, or vice versa.

Not shown yet: a start/stop action for each service. The cards already show latency, process owner, model list, TaskOS facts, and a refresh control.

---

## 6. Approvals

Every mutation in the safety model requires an explicit, one-time approval — nothing is auto-granted.

### Reviewing the queue

Each pending request is a **card** showing:

| Field | Meaning |
|---|---|
| Action | What the request would do (e.g. `kill-switch`, `cleanup_temp_cache`) |
| Tier badge | The tier that governs the request |
| Status | `pending` in this build |
| Requested state | The state being asked for (e.g. Engaged / Released for the kill switch) |
| Rollback ID | The rollback manifest to use if the change must be reverted |
| Plan hash | The hash of the signed plan; do not approve a request whose hash you do not trust |
| Expires | When the request lapses; expired requests cannot be approved |

### Acting on a request

- **Approve** — type the literal string `CONFIRM` in the box and click Approve. A wrong value is refused and the request is not consumed.
- **Defer** — leaves the request pending; it expires on its own.
- A **Tier 3** request also needs admin elevation; the UI refuses an approve with a non-admin confirm value.

Every decision is posted with the plan's nonce and recorded in the audit chain. A replayed nonce is rejected across restarts, and a failed apply leaves the nonce consumed so you cannot retry into a different outcome.

### Hard rules the engine upholds

No wildcard deletion; no symlink, junction, or reparse-point traversal; no deletion from Desktop/Documents/Downloads/cloud-sync roots; Recycle-Bin-or-quarantine only; 500-file / 2-GiB batch caps; and fail-closed on any ambiguous path, ACL, ownership, or mount state.

---

## 7. Daily reports

A nine-section markdown report is generated locally on schedule (default **08:00** local) and written to `%LOCALAPPDATA%\agy-host\reports\YYYY-MM-DD.md`:

1. **Header / posture** — date, generated time, kill-switch state
2. **Host health** — disk, updates, battery, temperature, OS, uptime
3. **Local services** — what the radar found
4. **TaskOS digest** — plans, leases, dirty repos, next action
5. **Swarm / agent status** — jobs, mesh targets, stale work
6. **Maintenance / quarantine** — dry-runs pending, actions taken, rollback IDs
7. **Safety / approvals** — pending and denied requests
8. **AI usage** — redacted model usage and latency
9. **Next best action** — one reversible recommendation

The schedule accepts a cron expression with up to 30 minutes of jitter, so a report may land slightly after 08:00. The Report page renders the nine sections as separate cards with a table of contents, syntax-highlighted code blocks, and **Expand all** / **Collapse all** controls; sections are collapsible (the first is open by default). It also offers **Copy report**, **Download Markdown**, and **Refresh**. The exact markdown stays available in a collapsed **Raw markdown** panel at the bottom. If the machine is off at the scheduled time, that day's report is not generated retroactively on wake.

---

## 8. Settings

The Settings page is organised into four areas:

### Kill switch (Tier 2, two-step)

The kill switch stops every mutation and discovery action immediately. Changing it is a Tier 2 action that takes **two steps**:

1. **Request a plan.** Tick or untick "Engage kill switch" and click **Request kill switch change**. The page calls the approval broker and shows a plan with its ID, requested state, tier, and expiry.
2. **Approve with typed confirmation.** Type the literal string `CONFIRM` into the **Type CONFIRM to approve** box and click **Approve and apply**. The server verifies the plan, requested state, nonce, and confirmation before persisting the change. Feedback appears under the form (`Kill switch: Engaged` / `Released`).

A bare boolean request with no plan is rejected. If the replay store is corrupt or unwritable, the request fails with a server error rather than being mistaken for a replay — retry after the store is fixed.

### Posture

A static statement of the fail-closed defaults (safety tier, egress, data directory, report schedule). Backend, report-time, quiet-hours, update-channel, and telemetry controls are not applied by this page; backend and schedule live in the config file and take effect on restart.

---

## 9. Notifications

Native Windows notifications are implemented through a hidden message-only window and `Shell_NotifyIconW` balloon tips. The host sends a notification for a ready daily report, a pending approval, and a kill-switch state change; each send is recorded in the audit log. If the notification subsystem is unavailable, the host degrades gracefully and the tray colour/tooltip and the relevant page remain the reliable cues.

---

## 10. Command line: `agy-hostctl`

```
agy-hostctl doctor
agy-hostctl mcp [list|capabilities|json]
```

- **`doctor`** migrates and loads the configuration, then verifies the audit chain. It prints a one-line summary and exits non-zero on config failure or tampering (`doctor audit: audit chain unverifiable at line N`).
- **`mcp list` / `capabilities` / `json`** print the read-only capability view of the local adapters, refreshing capabilities from loopback adapters within a 10-second timeout.

---

## 11. Configuration reference

File: `%LOCALAPPDATA%\agy-host\config\config.json` — schema version 2.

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

Rules worth knowing:

- **Fail-closed normalisation runs on every load.** Tier is forced to 0, egress to `deny`, mutations to `false`, kill switch to `false`, telemetry to `false`, discovery and chat to loopback-only. Editing the file to widen any of these has no effect — the values are overwritten, not trusted.
- `reporting.schedule` and `reporting.local_time` are aliases kept in sync; when they disagree, `schedule` wins.
- Unknown or corrupt values become the safe default rather than producing an error.
- WebHost state (session token, CSRF token, replay protection) lives in `state\` and is not user-editable.

---

## 12. Safety model

### Tiers

| Tier | Examples | Confirmation |
|---|---|---|
| **0 — Silent read-only** | scan, status, inventory, dry-run, hashing | None — auto-approved |
| **1 — Notify** | app-owned cache/config | Recorded in the audit log |
| **2 — Explicit confirm** | temp cleanup → Recycle Bin, service restart, **kill switch** | Signed plan + type `CONFIRM` |
| **3 — Admin + typed confirm** | registry writes, service/task change, self-update | Admin **and** type `CONFIRM` |
| **4 — Never automatable** | boot/UEFI, drivers, Defender/firewall, credentials, ACL takeover | Refused, always |

### Audit trail

Every approval decision, kill-switch change, report generation, and daemon start/stop is appended to `audit\audit.jsonl` as a hash-linked chain: each entry records the hash of the previous one. `AuditLog.Verify()` recomputes the whole chain, `Append` refuses to extend a tampered log, and `agy-hostctl doctor` runs the check and reports the first bad line. Treat the audit log as actively checked tamper-evidence.

---

## 13. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| No tray icon after startup | Explorer restarted before re-registration, or the process exited | Re-run `agy-host.exe`; check `logs\` |
| Tray icon wrong colour | Icon is colour-only; check the tooltip | Hover for the text cue |
| Chat says "Chat unavailable" | No provider on the loopback port | Start Magpie/Ollama/LM Studio; verify the port |
| Streaming stops early or the full reply never appears | Provider cannot stream, or the request was cancelled | Check the feedback line; press Send again to retry |
| Integrations page shows nothing | Radar disabled or all providers down | Check `discovery.enabled`; run `agy-hostctl doctor` |
| Non-loopback warning for Magpie | Provider bound to a LAN address | Reconfigure the provider to bind `127.0.0.1` |
| Kill switch request fails with a server error | Replay store corrupt or unwritable | Fix `state\replay.json` / its directory; retry |
| Approve click says "Type CONFIRM" | Typed confirmation does not match | Type the literal `CONFIRM` exactly |
| Kill switch still shows "Unknown" | Status fetch failed | Reload the page; check the tray |
| Settings shows no chat/schedule controls | Those panels are informational or disabled in this build | Edit `config\config.json`; backend and schedule apply at restart |
| Report card layout or TOC looks wrong | The page renders markdown into DOM cards, not raw text | Reload the page; open `reports\YYYY-MM-DD.md` directly if needed |
| No toast when a report is ready | Toast subsystem unavailable, or the audit log explains a failed send | Check the tray / report page and the audit log |
| Config edits keep reverting | Fail-closed normalisation overrides unsafe values | Expected; the file cannot widen safety |
| `doctor` reports audit issues | Audit chain missing or tampered | Check `audit\audit.jsonl`; restore from backup |
| Doctor menu item opens the wrong page | Tray wiring was stale | Rebuild/restart; the Doctor action now opens `/doctor` |

---

## 14. Uninstall

- **Archive install:** stop the tray (right-click → Quit), then delete the extracted folder and, if you want a clean slate, `%LOCALAPPDATA%\agy-host\` (reports, audit history, and config are inside — back up `reports\` first if you need them).
- **Installer install:** uninstall from Settings → Apps ("AGY Host Assistant") like any per-user app, leaving `%LOCALAPPDATA%\agy-host\` data intact unless you remove it yourself.
- Nothing is written to the registry, no service is created, and no Run key is set, so there is nothing else to clean up.

---

## 15. Known limitations

| # | Limitation | Workaround |
|---|---|---|
| 1 | Windows toast delivery depends on the local notification subsystem | Watch the tray icon and report/approvals pages |
| 2 | Chat history stores metadata only, not message text | Keep your own notes if you need conversation content |
| 3 | Named-pipe IPC is a scaffold; no SID check | Tray and daemon share one process |
| 4 | `agy-host-elevated.exe` is a banner-only scaffold | Ignore it |
| 5 | The published installer is unsigned | Verify `checksums.txt`, or install from the archive |
| 6 | Doctor page is read-only; full chain verification needs the CLI | Run `agy-hostctl doctor` from a terminal |
| 7 | Quiet hours, autostart runtime changes, and update channel are not applied by Settings | Configure on host / use the installer's opt-in task |

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*