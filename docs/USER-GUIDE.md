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
| Amber | Approval(s) pending |
| Red | Kill switch engaged or a critical service down |
| Grey | Unknown / starting |

**Accessibility note:** the five icons are identical solid circles that differ only by colour. At small tray sizes, or if you are colour-blind, hover the icon — the tooltip text ("AGY Host — Healthy", "AGY Host — N approval(s) pending", "AGY Host — Kill Switch Engaged") is the reliable cue.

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
| Menu → Doctor | Also opens Settings — there is no separate diagnostics view yet |
| Menu → Quit | Stops the tray process |

If Explorer restarts (for example after a display-driver crash), the tray icon re-registers itself automatically.

---

## 4. Chat

The chat page sends your message to the configured local provider and shows the complete response.

- **Providers:** Magpie on `127.0.0.1:3425` by default; Ollama (`11434`) and LM Studio (`1234`) are also probed. Everything is loopback-only — a non-loopback base URL is rejected, as are HTTPS, embedded credentials, query strings, and fragments.
- **Model picker:** a single static `Default local model` option in this build. A model-catalogue endpoint is in flight for the next release.
- **Streaming:** not implemented. The request is a single POST; the full reply appears at once. There is no cancel button.
- **History:** none. Each message stands alone.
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

Not shown yet (a polish batch lands next release): latency, process owner, TaskOS detail, and a refresh button.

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

The schedule accepts a cron expression with up to 30 minutes of jitter, so a report may land slightly after 08:00. The Report page renders the nine sections as separate cards and offers **Copy**, **Download Markdown**, and **Refresh** buttons. If the machine is off at the scheduled time, that day's report is not generated retroactively on wake.

---

## 8. Settings

The Settings page currently contains **two sections**:

### Kill switch (Tier 2, two-step)

The kill switch stops every mutation and discovery action immediately. Changing it is a Tier 2 action that takes **two steps**:

1. **Request a plan.** Tick or untick "Engage kill switch" and click **Request kill switch change**. The page calls the approval broker and shows a plan with its ID, requested state, tier, and expiry.
2. **Approve with typed confirmation.** Type the literal string `CONFIRM` into the **Type CONFIRM to approve** box and click **Approve and apply**. The server verifies the plan, requested state, nonce, and confirmation before persisting the change. Feedback appears under the form (`Kill switch: Engaged` / `Released`).

A bare boolean request with no plan is rejected. If the replay store is corrupt or unwritable, the request fails with a server error rather than being mistaken for a replay — retry after the store is fixed.

### Posture

A static statement of the fail-closed defaults (safety tier, egress, data directory, report schedule). There are **no** chat-backend, report-time, quiet-hours, update-channel, or telemetry tabs in this build — those controls exist only in the config file.

---

## 9. Notifications

**There are no Windows notifications in this build.** The toast call site is a placeholder that writes an audit entry and returns — no OS toast is raised, nothing appears in Action Center, and Focus Assist is never involved. When a report is ready or an approval is pending, watch the tray colour/tooltip or open the relevant page. Native WinRT toasts are planned but not implemented.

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
| Chat reply never streams | Streaming is not implemented | Expected; the full reply appears at once |
| Integrations page shows nothing | Radar disabled or all providers down | Check `discovery.enabled`; run `agy-hostctl doctor` |
| Non-loopback warning for Magpie | Provider bound to a LAN address | Reconfigure the provider to bind `127.0.0.1` |
| Kill switch request fails with a server error | Replay store corrupt or unwritable | Fix `state\replay.json` / its directory; retry |
| Approve click says "Type CONFIRM" | Typed confirmation does not match | Type the literal `CONFIRM` exactly |
| Kill switch still shows "Unknown" | Status fetch failed | Reload the page; check the tray |
| Settings missing chat/report tabs | Only two sections shipped | Edit `config\config.json` instead |
| Report page is unformatted text | Page renders markdown as text | Open `reports\YYYY-MM-DD.md` directly |
| No toast when a report is ready | Toasts are not implemented | Check the tray / report page |
| Config edits keep reverting | Fail-closed normalisation overrides unsafe values | Expected; the file cannot widen safety |
| `doctor` reports audit issues | Audit chain missing or tampered | Check `audit\audit.jsonl`; restore from backup |
| Doctor menu item does nothing new | It opens Settings; no diagnostics view | Run `agy-hostctl doctor` from a terminal |

---

## 14. Uninstall

- **Archive install:** stop the tray (right-click → Quit), then delete the extracted folder and, if you want a clean slate, `%LOCALAPPDATA%\agy-host\` (reports, audit history, and config are inside — back up `reports\` first if you need them).
- **Installer install:** uninstall from Settings → Apps ("AGY Host Assistant") like any per-user app, leaving `%LOCALAPPDATA%\agy-host\` data intact unless you remove it yourself.
- Nothing is written to the registry, no service is created, and no Run key is set, so there is nothing else to clean up.

---

## 15. Known limitations

| # | Limitation | Workaround |
|---|---|---|
| 1 | No Windows toasts | Watch the tray icon |
| 2 | Chat has no conversation history persistence | History lives in the page until you reload |
| 3 | Named-pipe IPC is a scaffold; no SID check | Tray and daemon share one process |
| 4 | `agy-host-elevated.exe` is a banner-only scaffold | Ignore it |
| 5 | The published installer is unsigned | Verify `checksums.txt`, or install from the archive |
| 6 | Doctor opens Settings; no diagnostics view | Run `agy-hostctl doctor` from a terminal |
| 7 | Dark theme only; no light/HC/reduced-motion modes | Use Windows high-contrast themes with care |

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*