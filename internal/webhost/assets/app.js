// AGY Host Assistant — local-first UI behaviour.
// Every network call is same-origin and loopback-only; no third-party assets.

(function () {
  "use strict";

  function csrfHeaders() {
    return { "Content-Type": "application/json" };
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
    if (!form || !input || !output) {
      return;
    }
    form.addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const message = input.value.trim();
      if (!message) {
        input.focus();
        return;
      }
      output.textContent = "…";
      try {
        const res = await fetch("/api/chat", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
          body: JSON.stringify({ message: message }),
        });
        const body = await res.text();
        output.textContent = body;
      } catch (err) {
        output.textContent = "Chat unavailable: " + err.message;
      }
      input.value = "";
    });
  }

  function initIntegrations() {
    const cards = document.getElementById("service-cards");
    const summary = document.getElementById("integrations-summary");
    const warnings = document.getElementById("integrations-warnings");
    if (!cards) {
      return;
    }
    Promise.all([getJSON("/api/discovery"), getJSON("/api/integrations")])
      .then(function (results) {
        const discovery = results[0] || {};
        const integrations = results[1] || {};
        const services = discovery.services || discovery.Services || [];
        renderServiceCards(cards, services);
        if (summary) {
          summary.textContent =
            services.length + " local service(s) discovered; " +
            (integrations.adapters || []).length + " adapter(s) registered.";
        }
        renderWarnings(warnings, discovery.warnings || discovery.Warnings || []);
      })
      .catch(function (err) {
        if (summary) {
          summary.textContent = "Could not load integration status: " + err.message;
        }
        renderWarnings(warnings, [String(err.message)]);
      });
  }

  function initReport() {
    const out = document.getElementById("report-output");
    if (!out) {
      return;
    }
    fetch("/api/report", { credentials: "same-origin" })
      .then(async function (res) {
        if (!res.ok) {
          throw new Error("HTTP " + res.status);
        }
        return res.text();
      })
      .then(function (text) {
        out.textContent = text;
      })
      .catch(function (err) {
        out.textContent = "No report available: " + err.message;
      });
  }

  function initApprovals() {
    const out = document.getElementById("approvals-output");
    if (!out) {
      return;
    }
    getJSON("/api/approvals")
      .then(function (items) {
        out.textContent = JSON.stringify(items, null, 2);
      })
      .catch(function (err) {
        out.textContent = "Approvals unavailable: " + err.message;
      });
  }

  function initMesh() {
    const out = document.getElementById("mesh-output");
    if (!out) {
      return;
    }
    out.textContent = "Mesh registry is loopback-only and read-only in this build.";
  }

  document.addEventListener("DOMContentLoaded", function () {
    initChat();
    initIntegrations();
    initReport();
    initApprovals();
    initMesh();
  });
})();
