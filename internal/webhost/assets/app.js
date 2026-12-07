// AGY Host Assistant — local-first UI behaviour.
// Every network call is same-origin and loopback-only; no third-party assets.

(function () {
  "use strict";

  function csrfToken() {
    const body = document.body;
    if (!body) {
      return "";
    }
    return body.getAttribute("data-csrf-token") || "";
  }

  function csrfHeaders() {
    const headers = { "Content-Type": "application/json" };
    const token = csrfToken();
    if (token) {
      headers["X-CSRF-Token"] = token;
    }
    return headers;
  }

  async function getJSON(path) {
    const res = await fetch(path, { credentials: "same-origin" });
    if (!res.ok) {
      throw new Error(path + " -> HTTP " + res.status);
    }
    return res.json();
  }

  function textNode(tag, text, className) {
    const el = document.createElement(tag);
    el.textContent = text;
    if (className) {
      el.className = className;
    }
    return el;
  }

  // readStream consumes a streamed response body and invokes onChunk for
  // every decoded piece. It returns false when the browser cannot stream the
  // body (no reader support), in which case the caller falls back to a single
  // buffered text read.
  async function readStream(res, onChunk) {
    if (!res.body || typeof res.body.getReader !== "function") {
      return false;
    }
    const reader = res.body.getReader();
    const decoder = new TextDecoder("utf-8");
    let sawChunk = false;
    try {
      for (;;) {
        const result = await reader.read();
        if (result.done) {
          break;
        }
        if (result.value && result.value.length) {
          sawChunk = true;
          onChunk(decoder.decode(result.value, { stream: true }));
        }
      }
      const tail = decoder.decode();
      if (tail) {
        sawChunk = true;
        onChunk(tail);
      }
    } catch (err) {
      throw err;
    }
    return sawChunk;
  }

  function statusLabel(value) {
    const known = {
      healthy: "Healthy",
      ready: "Ready",
      online: "Online",
      degraded: "Degraded",
      offline: "Offline",
      error: "Error",
      unknown: "Unknown",
    };
    return known[String(value || "unknown").toLowerCase()] || String(value || "Unknown");
  }

  function renderServiceCards(container, services) {
    container.textContent = "";
    if (!services || services.length === 0) {
      container.appendChild(textNode("p", "No local services discovered yet.", "muted"));
      return;
    }
    const list = document.createElement("ul");
    list.className = "cards";
    list.setAttribute("role", "list");
    services.forEach(function (svc) {
      const item = document.createElement("li");
      item.className = "card";
      item.setAttribute("role", "listitem");

      const name = svc.name || svc.Name || "service";
      item.appendChild(textNode("h3", name));

      const status = svc.status || svc.Status || "unknown";
      const badge = textNode("span", statusLabel(status), "status status-" + String(status).toLowerCase());
      badge.setAttribute("data-service", name);
      item.appendChild(badge);

      if (svc.port || svc.Port) {
        item.appendChild(textNode("p", "Port " + (svc.port || svc.Port), "muted"));
      }
      if (svc.version || svc.Version) {
        item.appendChild(textNode("p", "Version " + (svc.version || svc.Version), "muted"));
      }
      list.appendChild(item);
    });
    container.appendChild(list);
  }

  function serviceFact(label, value) {
    const dt = document.createElement("dt");
    dt.textContent = label;
    const dd = document.createElement("dd");
    dd.textContent = value === undefined || value === null || value === "" ? "—" : String(value);
    dt.appendChild(dd);
    return dt;
  }

  // latencyLabel renders a probe latency in milliseconds. It never invents a
  // value: an unknown latency stays "unknown" rather than being shown as 0 ms.
  function latencyLabel(latencyMs) {
    if (latencyMs === undefined || latencyMs === null || latencyMs === "") {
      return "unknown";
    }
    const value = Number(latencyMs);
    if (!isFinite(value) || value < 0) {
      return "unknown";
    }
    return Math.round(value) + " ms";
  }

  // renderServiceCard builds one integration service card. It surfaces the
  // advertised metadata: status, port, PID, owner, signature state, models,
  // capabilities, and the observed adapter latency when the capability
  // snapshot knows about this service.
  function renderServiceCard(svc, capabilities) {
    const item = document.createElement("li");
    item.className = "card";
    item.setAttribute("role", "listitem");

    const name = svc.name || svc.Name || "service";
    item.setAttribute("data-service", name);

    const heading = textNode("h3", name);
    item.appendChild(heading);

    const status = svc.status || svc.Status || "unknown";
    const badge = textNode("span", statusLabel(status), "status status-" + String(status).toLowerCase());
    badge.setAttribute("data-service-status", name);
    item.appendChild(badge);

    const capability = capabilities ? capabilities[name] : null;
    const facts = document.createElement("dl");
    facts.className = "approval-facts";
    facts.appendChild(serviceFact("Port", svc.port || svc.Port || "—"));
    facts.appendChild(serviceFact("PID", svc.pid || svc.PID || "—"));
    facts.appendChild(serviceFact("Owner", svc.owner || svc.Owner || "—"));
    facts.appendChild(serviceFact("Signed", svc.signed || svc.Signed ? "Yes" : "No"));
    facts.appendChild(serviceFact("Version", svc.version || svc.Version || "—"));
    facts.appendChild(serviceFact(
      "Latency",
      capability && capability.latency_ms !== undefined && capability.latency_ms !== null
        ? latencyLabel(capability.latency_ms)
        : "unknown"
    ));
    item.appendChild(facts);

    const models = svc.models || svc.Models || (capability && capability.models) || [];
    if (models.length > 0) {
      item.appendChild(textNode("p", "Models: " + models.join(", "), "muted"));
    }
    const capabilitiesList = svc.capabilities || svc.Capabilities || [];
    if (capabilitiesList.length > 0) {
      item.appendChild(textNode("p", "Capabilities: " + capabilitiesList.join(", "), "muted"));
    }
    const endpoints = svc.endpoints || svc.Endpoints || [];
    if (endpoints.length > 0) {
      item.appendChild(textNode("p", "Endpoints: " + endpoints.join(", "), "muted"));
    }
    return item;
  }

  function renderWarnings(list, warnings) {
    list.textContent = "";
    (warnings || []).forEach(function (w) {
      const li = document.createElement("li");
      li.className = "warnings";
      li.textContent = w;
      list.appendChild(li);
    });
    if (!warnings || warnings.length === 0) {
      list.appendChild(textNode("li", "No warnings.", "muted"));
    }
  }

  function initChat() {
    const form = document.getElementById("chat-form");
    const input = document.getElementById("chat-input");
    const output = document.getElementById("chat-output");
    const transcript = document.getElementById("chat-transcript");
    const picker = document.getElementById("model-picker");
    const modelStatus = document.getElementById("model-status");
    const feedback = document.getElementById("chat-feedback");
    const sendButton = document.getElementById("chat-send");
    const stopButton = document.getElementById("chat-stop");
    if (!form || !input || !output) {
      return;
    }

    let controller = null;

    function setFeedback(message, isError) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = isError ? "error" : "muted";
      }
    }

    function appendTurn(role, text) {
      if (!transcript) {
        return null;
      }
      const item = document.createElement("li");
      item.className = "card chat-turn";
      item.setAttribute("role", "listitem");
      item.setAttribute("data-role", role);
      item.appendChild(textNode("h3", role === "user" ? "You" : "Assistant"));
      const body = document.createElement("p");
      body.className = "chat-turn-body";
      body.textContent = text;
      item.appendChild(body);
      transcript.appendChild(item);
      return body;
    }

    async function loadModels() {
      if (!picker) {
        return;
      }
      try {
        const catalogue = await getJSON("/api/chat/models");
        const models = (catalogue && catalogue.models) || [];
        const warnings = (catalogue && catalogue.warnings) || [];
        picker.textContent = "";
        const fallback = document.createElement("option");
        fallback.value = "";
        fallback.textContent = catalogue && catalogue.selected
          ? "Default (" + catalogue.selected + ")"
          : "Default local model";
        picker.appendChild(fallback);
        models.forEach(function (model) {
          const option = document.createElement("option");
          option.value = model.id;
          option.textContent = model.name ? model.name + " — " + model.id : model.id;
          picker.appendChild(option);
        });
        if (modelStatus) {
          const provider = catalogue && catalogue.provider ? catalogue.provider + " · " : "";
          modelStatus.textContent =
            provider +
            models.length +
            " model(s) available" +
            (warnings.length ? " · " + warnings.join("; ") : "");
        }
      } catch (err) {
        if (modelStatus) {
          modelStatus.textContent = "Model catalogue unavailable: " + err.message;
        }
      }
    }

    form.addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const message = input.value.trim();
      if (!message) {
        input.focus();
        return;
      }
      const selectedModel = picker ? picker.value : "";
      appendTurn("user", message);
      input.value = "";
      setFeedback("Waiting for the local model…", false);
      if (sendButton) {
        sendButton.disabled = true;
      }
      if (stopButton) {
        stopButton.hidden = false;
      }
      const assistantBody = appendTurn("assistant", "");
      output.textContent = "";

      controller = typeof AbortController === "function" ? new AbortController() : null;
      try {
        const res = await fetch("/api/chat", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
          body: JSON.stringify({ message: message, model: selectedModel }),
          signal: controller ? controller.signal : undefined,
        });
        if (!res.ok) {
          throw new Error("HTTP " + res.status);
        }
        const streamed = await readStream(res, function (chunk) {
          output.textContent += chunk;
          if (assistantBody) {
            assistantBody.textContent += chunk;
          }
        });
        if (!streamed) {
          const body = await res.text();
          output.textContent = body;
          if (assistantBody) {
            assistantBody.textContent = body;
          }
        }
        setFeedback("Response complete.", false);
      } catch (err) {
        const aborted = err && (err.name === "AbortError" || err.message === "aborted");
        setFeedback(aborted ? "Generation stopped." : "Chat unavailable: " + err.message, !aborted);
      } finally {
        controller = null;
        if (sendButton) {
          sendButton.disabled = false;
        }
        if (stopButton) {
          stopButton.hidden = true;
        }
      }
    });

    if (stopButton) {
      stopButton.addEventListener("click", function () {
        if (controller) {
          controller.abort();
        }
      });
    }

    loadModels();
  }

  function initIntegrations() {
    const cards = document.getElementById("service-cards");
    const summary = document.getElementById("integrations-summary");
    const warnings = document.getElementById("integrations-warnings");
    const feedback = document.getElementById("integrations-feedback");
    const taskosFacts = document.getElementById("taskos-facts");
    const refreshButton = document.getElementById("integrations-refresh");
    const reloadButton = document.getElementById("integrations-reload");
    if (!cards) {
      return;
    }

    function setFeedback(message, isError) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = isError ? "error" : "muted";
      }
    }

    function renderTaskOS(status) {
      if (!taskosFacts) {
        return;
      }
      taskosFacts.textContent = "";
      if (!status) {
        taskosFacts.appendChild(serviceFact("Status", "unavailable"));
        return;
      }
      const online = !!status.online;
      taskosFacts.appendChild(serviceFact("Status", online ? "Online" : "Offline"));
      taskosFacts.appendChild(serviceFact("Endpoint", status.endpoint || "—"));
      taskosFacts.appendChild(serviceFact("Port", status.port || "—"));
      taskosFacts.appendChild(serviceFact("PID file", status.pid_file || "—"));
      taskosFacts.appendChild(serviceFact("Stale PID", status.stale_pid ? "Yes" : "No"));
      const checks = status.checks || {};
      Object.keys(checks).forEach(function (name) {
        taskosFacts.appendChild(serviceFact("Check " + name, checks[name]));
      });
    }

    async function refreshCapabilities() {
      if (!refreshButton) {
        return;
      }
      refreshButton.disabled = true;
      setFeedback("Refreshing local adapter capabilities…", false);
      try {
        const res = await fetch("/api/integrations/refresh", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
        });
        const body = await res.json().catch(function () {
          return {};
        });
        if (!res.ok) {
          throw new Error(body.error ? body.error : "HTTP " + res.status);
        }
        setFeedback("Capabilities refreshed at " + (body.updated || "now") + ".", false);
        await load();
      } catch (err) {
        setFeedback("Capability refresh failed: " + err.message, true);
      } finally {
        refreshButton.disabled = false;
      }
    }

    async function load() {
      try {
        const results = await Promise.all([
          getJSON("/api/discovery"),
          getJSON("/api/integrations"),
          getJSON("/api/taskos"),
          getJSON("/api/integrations/capabilities").catch(function () {
            return {};
          }),
        ]);
        const discovery = results[0] || {};
        const integrations = results[1] || {};
        const taskosStatus = results[2] || null;
        const capabilityPayload = results[3] || {};
        const services = discovery.services || discovery.Services || [];
        const capabilities = capabilityPayload.capabilities || {};

        cards.textContent = "";
        if (!services || services.length === 0) {
          cards.appendChild(textNode("p", "No local services discovered yet.", "muted"));
        } else {
          const list = document.createElement("ul");
          list.className = "cards";
          list.setAttribute("role", "list");
          services.forEach(function (svc) {
            list.appendChild(renderServiceCard(svc, capabilities));
          });
          cards.appendChild(list);
        }

        if (summary) {
          summary.textContent =
            services.length + " local service(s) discovered; " +
            (integrations.adapters || []).length + " adapter(s) registered.";
        }

        const allWarnings = []
          .concat(discovery.warnings || discovery.Warnings || [])
          .concat((taskosStatus && taskosStatus.warnings) || []);
        renderWarnings(warnings, allWarnings);
        renderTaskOS(taskosStatus);
        if (!feedback.textContent) {
          setFeedback("Loaded.", false);
        }
      } catch (err) {
        if (summary) {
          summary.textContent = "Could not load integration status: " + err.message;
        }
        renderWarnings(warnings, [String(err.message)]);
        setFeedback("Could not load integration status: " + err.message, true);
      }
    }

    if (refreshButton) {
      refreshButton.addEventListener("click", refreshCapabilities);
    }
    if (reloadButton) {
      reloadButton.addEventListener("click", function () {
        setFeedback("Reloading discovered services…", false);
        load();
      });
    }

    load();
  }

  // reportSections splits the daily report markdown into its nine numbered
  // sections. The generated report always uses "## N. Title" headings; a
  // report without them is still rendered as a single unnamed section rather
  // than being silently dropped.
  function reportSections(markdown) {
    const lines = String(markdown || "").split(/\r?\n/);
    const sections = [];
    let current = null;
    lines.forEach(function (line) {
      const heading = /^##\s+(\d+)\.\s*(.+)$/.exec(line);
      if (heading) {
        current = { number: heading[1], title: heading[2].trim(), lines: [] };
        sections.push(current);
        return;
      }
      if (current) {
        current.lines.push(line);
      } else if (line.trim() !== "") {
        current = { number: "", title: "Overview", lines: [] };
        sections.push(current);
        current.lines.push(line);
      }
    });
    return sections;
  }

  function renderReportSections(container, markdown) {
    container.textContent = "";
    const sections = reportSections(markdown);
    if (sections.length === 0) {
      container.appendChild(textNode("p", "The report has no sections yet.", "muted"));
      return;
    }
    sections.forEach(function (section) {
      const card = document.createElement("article");
      card.className = "card";
      card.setAttribute("role", "listitem");
      card.setAttribute("data-report-section", section.number || "overview");
      const heading = document.createElement("h3");
      heading.textContent = section.number ? section.number + ". " + section.title : section.title;
      card.appendChild(heading);
      const body = document.createElement("pre");
      body.className = "report-section-body";
      body.textContent = section.lines.join("\n").replace(/^\n+|\n+$/g, "");
      card.appendChild(body);
      container.appendChild(card);
    });
  }

  function initReport() {
    const out = document.getElementById("report-output");
    const container = document.getElementById("report-sections");
    const feedback = document.getElementById("report-feedback");
    const copyButton = document.getElementById("report-copy");
    const downloadButton = document.getElementById("report-download");
    const refreshButton = document.getElementById("report-refresh");
    if (!out) {
      return;
    }

    let markdown = "";

    function setFeedback(message, isError) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = isError ? "error" : "muted";
      }
    }

    async function load() {
      setFeedback("Loading report…", false);
      try {
        const res = await fetch("/api/report", { credentials: "same-origin" });
        if (!res.ok) {
          throw new Error("HTTP " + res.status);
        }
        markdown = await res.text();
        out.textContent = markdown;
        if (container) {
          renderReportSections(container, markdown);
        }
        setFeedback("Report loaded.", false);
      } catch (err) {
        markdown = "";
        out.textContent = "No report available: " + err.message;
        if (container) {
          container.textContent = "";
          container.appendChild(textNode("p", "No report available: " + err.message, "error"));
        }
        setFeedback("No report available: " + err.message, true);
      }
    }

    if (copyButton) {
      copyButton.addEventListener("click", async function () {
        if (!markdown) {
          setFeedback("There is no report to copy.", true);
          return;
        }
        try {
          if (navigator.clipboard && navigator.clipboard.writeText) {
            await navigator.clipboard.writeText(markdown);
          } else {
            const scratch = document.createElement("textarea");
            scratch.value = markdown;
            scratch.setAttribute("aria-hidden", "true");
            document.body.appendChild(scratch);
            scratch.select();
            document.execCommand("copy");
            document.body.removeChild(scratch);
          }
          setFeedback("Report copied to the clipboard.", false);
        } catch (err) {
          setFeedback("Could not copy the report: " + err.message, true);
        }
      });
    }

    if (downloadButton) {
      downloadButton.addEventListener("click", function () {
        if (!markdown) {
          setFeedback("There is no report to export.", true);
          return;
        }
        const blob = new Blob([markdown], { type: "text/markdown;charset=utf-8" });
        const url = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = url;
        link.download = "agy-host-daily-report.md";
        document.body.appendChild(link);
        link.click();
        document.body.removeChild(link);
        URL.revokeObjectURL(url);
        setFeedback("Report exported as Markdown.", false);
      });
    }

    if (refreshButton) {
      refreshButton.addEventListener("click", load);
    }

    load();
  }

  // ---- Approvals decision UI -------------------------------------------------

  function approvalField(label, value) {
    const dt = document.createElement("dt");
    dt.textContent = label;
    const dd = document.createElement("dd");
    dd.textContent = value === undefined || value === null || value === "" ? "—" : String(value);
    dt.appendChild(dd);
    return dt;
  }

  function renderApprovalCard(item, onDecision) {
    const card = document.createElement("li");
    card.className = "card approval-card";
    card.setAttribute("role", "listitem");
    card.setAttribute("data-request-id", item.id || "");

    card.appendChild(textNode("h4", item.action || "approval"));

    const badge = textNode("span", item.tier || "unknown tier", "status status-degraded");
    badge.setAttribute("data-approval-tier", item.tier || "");
    card.appendChild(badge);

    const status = textNode("span", item.status || "pending", "status status-" + String(item.status || "pending"));
    status.setAttribute("data-approval-status", item.status || "");
    card.appendChild(status);

    const facts = document.createElement("dl");
    facts.className = "approval-facts";
    facts.appendChild(approvalField("Plan", item.id || "—"));
    facts.appendChild(approvalField("Requested state", item.active === undefined || item.active === null ? "—" : item.active ? "Engaged" : "Released"));
    facts.appendChild(approvalField("Rollback ID", item.rollback_id || "—"));
    facts.appendChild(approvalField("Plan hash", item.plan_hash || "—"));
    facts.appendChild(approvalField("Expires", item.expires || "—"));
    card.appendChild(facts);

    const actions = document.createElement("div");
    actions.className = "approval-actions";

    const approve = document.createElement("button");
    approve.type = "button";
    approve.className = "approval-approve";
    approve.textContent = "Approve";
    approve.setAttribute("aria-label", "Approve " + (item.action || "approval"));

    const defer = document.createElement("button");
    defer.type = "button";
    defer.className = "approval-defer";
    defer.textContent = "Defer";
    defer.setAttribute("aria-label", "Defer " + (item.action || "approval"));

    const confirmLabel = document.createElement("label");
    confirmLabel.className = "approval-confirm-label";
    confirmLabel.htmlFor = "confirm-" + item.id;
    confirmLabel.textContent = "Type CONFIRM";
    const confirmInput = document.createElement("input");
    confirmInput.type = "text";
    confirmInput.id = "confirm-" + item.id;
    confirmInput.className = "approval-confirm";
    confirmInput.autocomplete = "off";
    confirmInput.spellcheck = false;
    confirmInput.setAttribute("aria-label", "Typed confirmation for " + (item.action || "approval"));

    approve.addEventListener("click", function () {
      const confirm = confirmInput.value.trim();
      if (confirm !== "CONFIRM") {
        setApprovalFeedback("Type CONFIRM to approve this request.", true);
        confirmInput.focus();
        return;
      }
      onDecision(item, "approve", confirm);
    });
    defer.addEventListener("click", function () {
      onDecision(item, "defer", "");
    });

    actions.appendChild(approve);
    actions.appendChild(defer);
    actions.appendChild(confirmLabel);
    actions.appendChild(confirmInput);
    card.appendChild(actions);
    return card;
  }

  function setApprovalFeedback(message, isError) {
    const feedback = document.getElementById("approvals-feedback");
    if (!feedback) {
      return;
    }
    feedback.textContent = message;
    feedback.className = isError ? "error" : "muted";
  }

  function initApprovals() {
    const list = document.getElementById("approvals-list");
    if (!list) {
      return;
    }

    async function refresh() {
      try {
        const items = (await getJSON("/api/approvals")) || [];
        list.textContent = "";
        const pending = items.filter(function (item) {
          return item.status === "pending";
        });
        if (pending.length === 0) {
          list.appendChild(textNode("li", "No pending approvals.", "muted"));
          setApprovalFeedback("No pending approvals.", false);
          return;
        }
        pending.forEach(function (item) {
          list.appendChild(renderApprovalCard(item, decide));
        });
        setApprovalFeedback(pending.length + " pending approval(s).", false);
      } catch (err) {
        list.textContent = "";
        list.appendChild(textNode("li", "Approvals unavailable: " + err.message, "error"));
        setApprovalFeedback("Approvals unavailable: " + err.message, true);
      }
    }

    async function decide(item, decision, confirm) {
      setApprovalFeedback("Recording " + decision + " decision…", false);
      try {
        const res = await fetch("/api/approvals/decision", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
          body: JSON.stringify({
            decision: decision,
            request_id: item.id,
            nonce: item.nonce,
            confirm: confirm,
          }),
        });
        if (!res.ok) {
          const body = await res.text();
          throw new Error("HTTP " + res.status + " " + body.trim());
        }
        setApprovalFeedback("Decision recorded: " + decision + ".", false);
        await refresh();
      } catch (err) {
        setApprovalFeedback("Decision failed: " + err.message, true);
      }
    }

    refresh();
  }

  // ---- Settings kill-switch UI ----------------------------------------------

  function setKillSwitchState(active) {
    const state = document.getElementById("kill-switch-state");
    const input = document.getElementById("kill-switch-input");
    if (state) {
      state.textContent = "Kill Switch: " + (active ? "Engaged" : "Released");
      state.setAttribute("data-state", active ? "active" : "inactive");
      state.className = "status status-" + (active ? "error" : "healthy");
    }
    if (input) {
      input.checked = !!active;
    }
  }

  function setKillSwitchFeedback(message, isError) {
    const feedback = document.getElementById("kill-switch-feedback");
    if (!feedback) {
      return;
    }
    feedback.textContent = message;
    feedback.className = isError ? "error" : "muted";
  }

  function initSettings() {
    const form = document.getElementById("kill-switch-form");
    const input = document.getElementById("kill-switch-input");
    const approveButton = document.getElementById("kill-switch-approve");
    const confirmInput = document.getElementById("kill-switch-confirm");
    const confirmLabel = document.getElementById("kill-switch-confirm-label");
    const approvalText = document.getElementById("kill-switch-approval");
    if (!form || !input) {
      return;
    }

    let pendingPlan = null;

    function showPending(plan) {
      pendingPlan = plan;
      if (approvalText) {
        approvalText.textContent = plan
          ? "Plan " + plan.id + " requests " + (plan.active ? "engaging" : "releasing") + " the kill switch. Tier 2 — explicit confirmation required. Expires " + plan.expires + "."
          : "No pending kill switch plan.";
      }
      if (approveButton && confirmInput && confirmLabel) {
        approveButton.hidden = !plan;
        confirmInput.hidden = !plan;
        confirmLabel.hidden = !plan;
        if (!plan) {
          confirmInput.value = "";
        }
      }
    }

    async function refreshStatus() {
      try {
        const status = await getJSON("/api/status");
        setKillSwitchState(!!status.kill_switch);
      } catch (err) {
        setKillSwitchFeedback("Could not read host status: " + err.message, true);
      }
      try {
        const items = (await getJSON("/api/approvals")) || [];
        const pending = items.find(function (item) {
          return item.action === "kill-switch" && item.status === "pending";
        });
        showPending(pending || null);
      } catch (err) {
        showPending(null);
      }
    }

    form.addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const submit = document.getElementById("kill-switch-submit");
      if (submit) {
        submit.disabled = true;
      }
      setKillSwitchFeedback("Requesting a typed kill-switch plan…", false);
      try {
        const res = await fetch("/api/settings/kill-switch/plan", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
          body: JSON.stringify({ active: input.checked }),
        });
        const body = await res.json().catch(function () {
          return {};
        });
        if (!res.ok) {
          throw new Error("HTTP " + res.status);
        }
        showPending(body);
        setKillSwitchFeedback("Plan created. Type CONFIRM and approve to apply it.", false);
      } catch (err) {
        setKillSwitchFeedback("Could not create kill-switch plan: " + err.message, true);
      } finally {
        if (submit) {
          submit.disabled = false;
        }
      }
    });

    if (approveButton) {
      approveButton.addEventListener("click", async function () {
        if (!pendingPlan) {
          setKillSwitchFeedback("No pending kill-switch plan.", true);
          return;
        }
        const confirm = confirmInput ? confirmInput.value.trim() : "";
        if (confirm !== "CONFIRM") {
          setKillSwitchFeedback("Type CONFIRM to approve this plan.", true);
          if (confirmInput) {
            confirmInput.focus();
          }
          return;
        }
        approveButton.disabled = true;
        setKillSwitchFeedback("Applying approved kill-switch plan…", false);
        try {
          const res = await fetch("/api/settings/kill-switch", {
            method: "POST",
            credentials: "same-origin",
            headers: csrfHeaders(),
            body: JSON.stringify({
              active: pendingPlan.active,
              request_id: pendingPlan.id,
              nonce: pendingPlan.nonce,
              confirm: confirm,
            }),
          });
          const body = await res.json().catch(function () {
            return {};
          });
          if (!res.ok) {
            throw new Error("HTTP " + res.status);
          }
          setKillSwitchState(!!body.kill_switch);
          setKillSwitchFeedback("Kill switch " + (body.kill_switch ? "engaged" : "released") + ".", false);
          showPending(null);
        } catch (err) {
          setKillSwitchFeedback("Kill switch change failed: " + err.message, true);
        } finally {
          approveButton.disabled = false;
        }
      });
    }

    refreshStatus();
    initChatHistory();
  }

  function initChatHistory() {
    const list = document.getElementById("chat-history-list");
    const template = document.getElementById("history-item-template");
    const feedback = document.getElementById("chat-history-feedback");
    if (!list || !template) return;

    async function loadHistory() {
      try {
        const data = await getJSON("/api/chat/history");
        const sessions = data.sessions || [];
        list.innerHTML = "";
        if (sessions.length === 0) {
          list.innerHTML = '<p class="muted">No saved chat sessions.</p>';
          return;
        }
        sessions.forEach(function (s) {
          const clone = template.content.cloneNode(true);
          const item = clone.querySelector(".history-item");
          item.setAttribute("data-conversation-id", s.conversation_id);
          const meta = clone.querySelector(".history-meta");
          meta.textContent = "Session: " + (s.conversation_id ? s.conversation_id.substring(0, 8) : "unknown") + "… | Model: " + (s.model || "default") + " | Backend: " + (s.backend || "magpie") + " | Created: " + (s.created_at || "recent");
          
          const delBtn = clone.querySelector(".history-delete");
          delBtn.addEventListener("click", async function () {
            try {
              const res = await fetch("/api/chat/history", {
                method: "DELETE",
                credentials: "same-origin",
                headers: csrfHeaders(),
                body: JSON.stringify({ conversation_id: s.conversation_id }),
              });
              if (!res.ok) throw new Error("HTTP " + res.status);
              loadHistory();
            } catch (err) {
              if (feedback) feedback.textContent = "Failed to delete session: " + err.message;
            }
          });
          list.appendChild(clone);
        });
      } catch (err) {
        if (feedback) feedback.textContent = "Could not load chat history: " + err.message;
      }
    }
    loadHistory();
  }

  function initMesh() {
    const out = document.getElementById("mesh-output");
    if (!out) {
      return;
    }
    out.textContent = "Mesh registry is loopback-only and read-only in this build.";
  }

  function initDoctor() {
    const status = document.getElementById("doctor-status");
    const discovery = document.getElementById("doctor-discovery");
    const taskos = document.getElementById("doctor-taskos");
    if (!status || !discovery || !taskos) return;

    function show(el, value) {
      el.textContent = JSON.stringify(value, null, 2);
    }
    function fail(el, err) {
      el.textContent = "Unavailable: " + err.message;
    }
    getJSON("/api/status").then(function (v) { show(status, v); }).catch(function (e) { fail(status, e); });
    getJSON("/api/discovery").then(function (v) { show(discovery, v); }).catch(function (e) { fail(discovery, e); });
    getJSON("/api/taskos").then(function (v) { show(taskos, v); }).catch(function (e) { fail(taskos, e); });
  }

  document.addEventListener("DOMContentLoaded", function () {
    initChat();
    initIntegrations();
    initReport();
    initApprovals();
    initSettings();
    initMesh();
    initDoctor();
  });
})();
