"use strict";

function prepareShareLinks(container) {
  for (const input of container.querySelectorAll("[data-absolute]")) {
    input.value = new URL(input.value, location.origin).href;
    input.addEventListener("focus", () => input.select());
  }
}

prepareShareLinks(document);

const feed = document.querySelector("#live-feed");
if (feed) {
  const gmCampaign = document.querySelector("[data-gm-campaign]");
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

  const source = "EventSource" in window ? new EventSource(base + "/events") : null;

  if (gmCampaign) {
    gmCampaign.addEventListener("submit", submitGMForm);
  }

  async function submitGMForm(event) {
    const form = event.target;
    if (form.method !== "post") return;
    event.preventDefault();
    if (form.hasAttribute("aria-busy")) return;

    const button = event.submitter;
    const action = button?.hasAttribute("formaction") ? button.formAction : form.action;
    const data = new FormData(form, button ?? undefined);
    const multipart = form.enctype === "multipart/form-data";
    const originalText = button?.textContent;
    let status = form.querySelector("[data-wait-status], .form-status");
    if (!status) {
      status = document.createElement("span");
      status.className = "form-status";
      status.setAttribute("role", "status");
      form.append(status);
    }
    status.textContent = "";
    status.classList.remove("form-error");
    form.setAttribute("aria-busy", "true");
    if (button) button.textContent = form.hasAttribute("data-wait") ? "Generating…" : "Saving…";

    try {
      const response = await fetch(action, {
        method: "POST",
        headers: { Accept: "application/json" },
        body: multipart ? data : new URLSearchParams(data),
      });
      if (!response.ok) {
        const message = (await response.text()).trim();
        status.textContent = response.status === 422 ? message : "Could not save this form. Try again.";
        status.classList.add("form-error");
        return;
      }

      // Clear only the submitted form, and only if it was not edited while saving.
      if (formStillMatches(form, button, data)) {
        if (multipart) {
          form.elements.markdown.value = "";
          const editor = form.elements.draft;
          editor.defaultValue = editor.value;
        } else {
          form.reset();
        }
      }
      status.textContent = "Saved.";
      await refresh();
    } catch (error) {
      status.textContent = "Could not confirm the save. Check the log before retrying.";
      status.classList.add("form-error");
    } finally {
      form.removeAttribute("aria-busy");
      if (button) button.textContent = originalText;
    }
  }

  function formStillMatches(form, button, submitted) {
    if (!form.isConnected) return false;
    const current = [...new FormData(form, button ?? undefined)];
    const original = [...submitted];
    return current.length === original.length && current.every(([name, value], index) => {
      const [oldName, oldValue] = original[index];
      if (name !== oldName) return false;
      if (value instanceof File && oldValue instanceof File) {
        return value.name === oldValue.name && value.size === oldValue.size &&
          (value.name === "" || value.lastModified === oldValue.lastModified);
      }
      return value === oldValue;
    });
  }

  // Reuse cards with editable forms so input state and selected files stay in the DOM.
  function refreshGMControls(page) {
    const controls = gmCampaign.querySelector(".tools");
    const updated = page.querySelector(".tools");
    const upcoming = [...updated.children];
    const current = new Map([...controls.children].map(card => [card.dataset.control, card]));
    const activeKeys = new Set(upcoming.map(card => card.dataset.control));
    for (const [key, card] of current) {
      if (!activeKeys.has(key)) card.remove();
    }

    let cursor = controls.firstElementChild;
    for (const next of upcoming) {
      const key = next.dataset.control;
      let card = current.get(key);
      if (!card || (["access", "schedule"].includes(key) && card.innerHTML !== next.innerHTML)) {
        if (card?.open) next.open = true;
        prepareShareLinks(next);
        if (card) {
          if (cursor === card) cursor = next;
          card.replaceWith(next);
        }
        card = next;
      }
      card.hidden = next.hidden;
      if (key === "draft-editor") {
        const editor = card.querySelector("textarea");
        const saved = next.querySelector("textarea").value;
        if (editor.value === editor.defaultValue) editor.value = saved;
        editor.defaultValue = saved;
      }
      if (card !== cursor) controls.insertBefore(card, cursor);
      cursor = card.nextElementSibling;
    }

    // The notify button has a listener. Keep it until the phase makes it obsolete.
    if (!page.querySelector("#notify")) {
      const links = gmCampaign.querySelector(".head-links");
      links.replaceChildren(...page.querySelector(".head-links").children);
    }
  }

  function refreshCharacterOptions(previous, next) {
    if (previous.dataset.partySize === next.dataset.partySize) return;
    for (const select of document.querySelectorAll("select[name=target]")) {
      const selected = select.value;
      select.replaceChildren(...Array.from(next.querySelectorAll("[data-character]"), row =>
        new Option(row.dataset.name, row.dataset.character)));
      if (Array.from(select.options).some(option => option.value === selected)) select.value = selected;
    }
  }

  // Append or remove individual log entries while keeping unrelated inline forms intact.
  function reconcileGMFeed(previous, next, existing) {
    const timeline = previous.querySelector(".timeline");
    const nextTimeline = next.querySelector(".timeline");
    const nextEntries = [...nextTimeline.querySelectorAll("[data-entry]")];
    const nextIDs = new Set(nextEntries.map(entry => entry.dataset.entry));
    const scrollTop = timeline.scrollTop;

    for (const [id, entry] of existing) {
      if (!nextIDs.has(id)) entry.remove();
    }
    if (nextEntries.length) {
      timeline.querySelector(".empty")?.remove();
      let cursor = timeline.firstElementChild;
      for (const entry of nextEntries) {
        const current = existing.get(entry.dataset.entry) ?? entry;
        if (current !== entry && !entry.querySelector("details")) current.querySelector("details")?.remove();
        if (current !== cursor) timeline.insertBefore(current, cursor);
        cursor = current.nextElementSibling;
      }
    } else {
      timeline.replaceChildren(...nextTimeline.children);
    }

    const oldParty = previous.querySelector(".party");
    const newParty = next.querySelector(".party");
    if (oldParty && newParty) {
      if (oldParty.innerHTML !== newParty.innerHTML) {
        newParty.open = oldParty.open;
        oldParty.replaceWith(newParty);
      }
    } else if (newParty) {
      timeline.before(newParty);
    } else {
      oldParty?.remove();
    }
    previous.querySelector(".feed-head").replaceWith(next.querySelector(".feed-head"));
    previous.dataset.currentPhase = next.dataset.currentPhase;
    previous.dataset.partySize = next.dataset.partySize;
    timeline.scrollTop = scrollTop;
  }

  function closeFeed() {
    stopped = true;
    source?.close();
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
      const response = await fetch(gmCampaign ? base : base + "/feed");
      if (response.status === 404) {
        closeFeed();
        return;
      }
      if (!response.ok || stopped) return;
      const template = document.createElement("template");
      template.innerHTML = await response.text();
      if (stopped) return;
      const page = gmCampaign && template.content.querySelector("[data-gm-campaign]");
      const next = gmCampaign ? page?.querySelector("#live-feed > .feed-content") : template.content.firstElementChild;
      if (!next) return;
      if (gmCampaign) refreshGMControls(page);
      if (next.outerHTML === rendered) return;
      const previous = feed.firstElementChild;
      if (gmCampaign) refreshCharacterOptions(previous, next);
      const phaseChanged = next.dataset.currentPhase !== feed.dataset.phase;
      if (!gmCampaign && !phaseChanged && feed.contains(document.activeElement) && document.activeElement.matches("textarea,input,button,summary")) {
        feed.addEventListener("focusout", () => setTimeout(refresh, 0), { once: true });
        return;
      }
      rendered = next.outerHTML;
      if (previous.querySelector(".party")?.open && next.querySelector(".party")) next.querySelector(".party").open = true;

      const existing = new Map(Array.from(previous.querySelectorAll("[data-entry]"), entry => [entry.dataset.entry, entry]));
      const added = [];
      for (const entry of next.querySelectorAll("[data-entry]")) {
        if (!seen.has(entry.dataset.entry)) {
          seen.add(entry.dataset.entry);
          added.push(entry);
          entry.classList.add("new");
        }
      }
      if (gmCampaign) {
        reconcileGMFeed(previous, next, existing);
        feed.dataset.phase = previous.dataset.currentPhase;
      } else {
        const scrollTop = previous.querySelector(".timeline").scrollTop;
        feed.replaceChildren(next);
        next.querySelector(".timeline").scrollTop = scrollTop;
      }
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
      if (phaseChanged && !gmCampaign) {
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

  source?.addEventListener("refresh", refresh);
  source?.addEventListener("closed", closeFeed);
  if (notify && navigator.serviceWorker && window.isSecureContext) {
    navigator.serviceWorker.register("/notifications.js").catch(() => {});
  }
}
