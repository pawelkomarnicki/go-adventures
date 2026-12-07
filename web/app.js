"use strict";

for (const input of document.querySelectorAll("[data-absolute]")) {
  input.value = new URL(input.value, location.origin).href;
  input.addEventListener("focus", () => input.select());
}

for (const form of document.querySelectorAll("[data-wait]")) {
  form.addEventListener("submit", () => {
    form.querySelector("button").disabled = true;
    form.querySelector("[data-wait-status]").textContent = "Generating a suggestion…";
  });
  window.addEventListener("pageshow", () => {
    form.querySelector("button").disabled = false;
    form.querySelector("[data-wait-status]").textContent = "";
  });
}

const feed = document.querySelector("#live-feed");
if (feed && "EventSource" in window) {
  const base = location.pathname.replace(/\/$/, "");
  const notice = document.querySelector("#session-notice");
  const notify = document.querySelector("#notify");
  const seen = new Set([...feed.querySelectorAll("[data-entry]")].map(entry => entry.dataset.entry));
  let rendered = feed.firstElementChild.outerHTML;
  let fetching = false;
  let queued = false;
  let stopped = false;

  if (notify && "Notification" in window && window.isSecureContext) {
    notify.hidden = Notification.permission !== "default";
    notify.addEventListener("click", async () => {
      const permission = await Notification.requestPermission();
      notify.hidden = permission !== "default";
      if (permission === "granted") {
        notice.textContent = "Notifications are enabled for this browser.";
        notice.hidden = false;
      }
    });
  }

  const source = new EventSource(base + "/events");

  function closeFeed() {
    stopped = true;
    source.close();
    if (notify) notify.hidden = true;
    feed.replaceChildren();
    notice.textContent = "This campaign view is no longer available.";
    notice.hidden = false;
  }

  async function refresh() {
    if (stopped) return;
    if (fetching) {
      queued = true;
      return;
    }
    fetching = true;
    try {
      const response = await fetch(base + "/feed");
      if (response.status === 404) {
        closeFeed();
        return;
      }
      if (!response.ok || stopped) return;
      const template = document.createElement("template");
      template.innerHTML = await response.text();
      if (stopped) return;
      const next = template.content.firstElementChild;
      if (!next || next.outerHTML === rendered) return;
      const previous = feed.firstElementChild;
      if (previous.dataset.partySize !== next.dataset.partySize) {
        for (const select of document.querySelectorAll("select[name=target]")) {
          const selected = select.value;
          select.replaceChildren(...Array.from(next.querySelectorAll("[data-character]"), row =>
            new Option(row.dataset.name, row.dataset.character)));
          if (Array.from(select.options).some(option => option.value === selected)) select.value = selected;
        }
        for (const controls of document.querySelectorAll("[data-needs-party]")) {
          controls.hidden = next.dataset.partySize === "0";
        }
      }
      const phaseChanged = next.dataset.currentPhase !== feed.dataset.phase;
      if (!phaseChanged && feed.contains(document.activeElement) && document.activeElement.matches("textarea,input,button,summary")) {
        feed.addEventListener("focusout", () => setTimeout(refresh, 0), { once: true });
        return;
      }
      rendered = next.outerHTML;
      if (previous.querySelector(".party")?.open && next.querySelector(".party")) next.querySelector(".party").open = true;

      const existing = new Map(Array.from(previous.querySelectorAll("[data-entry]"), entry => [entry.dataset.entry, entry]));
      const added = [];
      for (const entry of next.querySelectorAll("[data-entry]")) {
        const old = existing.get(entry.dataset.entry);
        const oldDetails = old?.querySelector("details");
        const newDetails = entry.querySelector("details");
        if (oldDetails && newDetails) {
          newDetails.open = oldDetails.open;
          const oldFields = [...oldDetails.querySelectorAll("textarea, input, select")];
          for (const field of newDetails.querySelectorAll("textarea, input, select")) {
            const previousField = oldFields.find(item => item.name === field.name);
            if (previousField && (field.tagName !== "SELECT" || [...field.options].some(option => option.value === previousField.value))) {
              field.value = previousField.value;
            }
          }
          if (oldDetails.querySelector("details")?.open) newDetails.querySelector("details").open = true;
        }
        if (!seen.has(entry.dataset.entry)) {
          seen.add(entry.dataset.entry);
          added.push(entry);
          entry.classList.add("new");
        }
      }
      const scrollTop = previous.querySelector(".timeline").scrollTop;
      feed.replaceChildren(next);
      next.querySelector(".timeline").scrollTop = scrollTop;
      if (added.length && document.hidden && "Notification" in window && Notification.permission === "granted") {
        const latest = base.startsWith("/watch/") ? added.at(-1) : added[0];
        const body = added.length > 1 ? `${added.length} new log entries` : `${latest.dataset.actor} · ${latest.dataset.kind}`;
        if (navigator.serviceWorker && window.isSecureContext) {
          navigator.serviceWorker.getRegistration().then(registration => {
            if (registration) return registration.showNotification(document.title, { body, tag: base });
            return new Notification(document.title, { body, tag: base });
          }).catch(() => {});
        }
      }
      if (phaseChanged) {
        if (document.hidden) {
          document.addEventListener("visibilitychange", () => location.reload(), { once: true });
        } else {
          location.reload();
        }
      }
    } catch (error) {
      // The next stream heartbeat retries after a network interruption.
    } finally {
      fetching = false;
      if (queued) {
        queued = false;
        refresh();
      }
    }
  }

  source.addEventListener("refresh", refresh);
  source.addEventListener("closed", closeFeed);
  if (notify && navigator.serviceWorker && window.isSecureContext) {
    navigator.serviceWorker.register("/notifications.js").catch(() => {});
  }
}
