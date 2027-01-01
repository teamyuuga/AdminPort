(() => {
  "use strict";
  const script = document.currentScript;
  const site = script?.dataset.site;
  const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
  if (!uuid.test(site || "") || !window.crypto?.randomUUID || window.AdminPort) return;
  if (navigator.globalPrivacyControl || navigator.doNotTrack === "1") return;

  const endpoint = new URL("/api/v1/collect", script.src);
  endpoint.searchParams.set("site", site);
  const prefix = "adminport:" + site + ":";
  const path = script.dataset.path || "/";
  const options = { credentials: "omit", referrerPolicy: "no-referrer", redirect: "error", cache: "no-store" };
  const label = /^[a-z][a-z0-9-]{0,63}$/;
  const allowedCampaigns = (script.dataset.campaigns || "").split(",");
  const queue = [];
  let mode = "disabled";
  let consent = false;
  let enabled = false;
  let ready = false;
  let changes = 0;
  let active = null;
  let sending = false;
  let tries = 0;
  let retry;
  let controller;
  let visitor = null;

  function read(storage, key) {
    try { return window[storage].getItem(prefix + key); }
    catch { return null; }
  }
  function save(storage, key, value) {
    try {
      if (value === null) window[storage].removeItem(prefix + key);
      else window[storage].setItem(prefix + key, value);
    } catch { /* Storage can be disabled. */ }
  }
  function referrer() {
    try {
      const from = new URL(document.referrer);
      return from.origin === location.origin ? "" : from.hostname.toLowerCase();
    } catch { return ""; }
  }
  function session() {
    if (!active) {
      try { active = JSON.parse(read("sessionStorage", "session")); }
      catch { active = null; }
    }
    const now = Date.now();
    if (!active || !uuid.test(active.id) || now - active.at >= 30 * 60_000 || active.visitor !== visitor) {
      active = { id: crypto.randomUUID(), visitor, at: now };
    }
    active.at = now;
    save("sessionStorage", "session", JSON.stringify(active));
    return active.id;
  }
  function persistent() { return mode === "consent" || mode === "external"; }
  function post(batch, signal) {
    return fetch(endpoint, {
      ...options, method: "POST", keepalive: true, signal,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(batch)
    });
  }
  async function flush() {
    if (!enabled || sending || !queue.length) return;
    clearTimeout(retry);
    sending = true;
    const revision = changes;
    const entries = queue.slice(0, 20);
    const batch = { session: entries[0].session, consent: persistent(), referrer: referrer() };
    if (visitor) batch.visitor = visitor;
    if (allowedCampaigns.length && allowedCampaigns[0]) {
      const campaign = new URL(location.href).searchParams.get("utm_campaign");
      if (label.test(campaign || "") && allowedCampaigns.includes(campaign)) batch.campaign = campaign;
    }
    const device = read("localStorage", "device");
    if (device) batch.device = device;
    batch.events = entries.filter(entry => entry.session === batch.session).map(entry => entry.event);
    controller = new AbortController();
    try {
      const res = await post(batch, controller.signal);
      if (changes !== revision) return;
      if (res.status === 409 || res.status === 410) {
        active = null;
        save("sessionStorage", "session", null);
        if (res.status === 410) {
          save("localStorage", "visitor", null);
          visitor = null;
        }
        queue.length = 0;
        enabled = false;
        start();
      } else if (res.ok || [400, 403, 415].includes(res.status)) {
        queue.splice(0, batch.events.length);
        tries = 0;
        if (res.status === 403) {
          enabled = false;
          queue.length = 0;
        }
      } else throw new Error("Analytics temporarily unavailable");
    } catch {
      if (changes !== revision) return;
      tries++;
      if (tries >= 4) queue.splice(0, batch.events.length);
    } finally {
      sending = false;
      controller = null;
      if (queue.length && enabled) {
        if (tries >= 4) tries = 0;
        retry = setTimeout(flush, tries ? 1000 * 2 ** tries : 0);
      }
    }
  }
  function record(name, value, extra = {}) {
    if (!enabled || queue.length >= 40) return;
    const event = { id: crypto.randomUUID(), name, path, at: new Date().toISOString(), ...extra };
    if (value) event.label = value;
    queue.push({session: session(), event});
    void flush();
  }
  function start() {
    if (!ready || enabled || mode === "disabled" || (persistent() && !consent) ||
        read("localStorage", "consent") === "denied") return;
    if (persistent()) {
      visitor = read("localStorage", "visitor");
      if (!uuid.test(visitor || "")) {
        visitor = crypto.randomUUID();
        save("localStorage", "visitor", visitor);
      }
    }
    enabled = true;
    record("page_view");
    startObservations();
  }
  let monitoring = false;
  function startObservations() {
    if (monitoring || !persistent()) return;
    monitoring = true;
    let remaining = 60;
    function observe(name, kind, extra) {
      if (enabled && consent && remaining > 0) {
        remaining--;
        record(name, kind, extra);
      }
    }
    if (script.dataset.heatmaps === "true") {
      const bucket = (portion) => Math.max(0, Math.min(11, Math.floor(portion * 12)));
      const layout = () => matchMedia("(max-width: 640px)").matches ? "compact" : "wide";
      let recent;
      let lastActivity = performance.now();
      let scrollBucket = -1;
      let activeSteps = 0;
      let scrollPending = false;
      document.addEventListener("click", event => {
        if (!event.isTrusted || !enabled || !consent || !(event.target instanceof Element)) return;
        lastActivity = performance.now();
        if (event.target.closest("form,input,select,textarea,[contenteditable],[data-adminport-ignore]")) return;
        const area = event.target.closest("[data-adminport-zone]");
        const zone = area?.dataset.adminportZone;
        if (!label.test(zone || "")) return;
        const rect = area.getBoundingClientRect();
        if (rect.width < 8 || rect.height < 8) return;
        const x = bucket((event.clientX - rect.left) / rect.width);
        const y = bucket((event.clientY - rect.top) / rect.height);
        const current = zone + ":" + x + ":" + y;
        const now = performance.now();
        const repeated = recent?.key === current && now - recent.at < 1000;
        recent = { key: current, at: now, count: repeated ? recent.count + 1 : 1 };
        const interactive = event.target.closest("a,button,summary,[role=button],[role=link]");
        const fields = { x, y, layout: layout(), zone };
        observe("heatmap", "click", fields);
        if (!interactive) observe("heatmap", "dead-click", fields);
        if (recent.count === 3) observe("heatmap", "repeat-click", fields);
      }, { passive: true });
      window.addEventListener("scroll", () => {
        if (!enabled || !consent || scrollPending) return;
        scrollPending = true;
        setTimeout(() => {
          scrollPending = false;
          lastActivity = performance.now();
          const height = document.documentElement.scrollHeight;
          const depth = bucket((scrollY + innerHeight) / Math.max(1, height));
          if (depth <= scrollBucket) return;
          scrollBucket = depth;
          observe("heatmap", "scroll", { layout: layout(), zone: "page", y: depth });
        }, 250);
      }, { passive: true });
      window.setInterval(() => {
        if (document.visibilityState !== "visible" || !document.hasFocus() ||
            !enabled || !consent || performance.now() - lastActivity > 30_000 || activeSteps >= 12) return;
        observe("heatmap", "attention", { layout: layout(), zone: "page", y: activeSteps++ });
      }, 5000);
    }
    if (script.dataset.performance === "true" && Math.random() < 0.1) {
      const timing = (name, ms) => {
        if (!Number.isFinite(ms) || ms <= 0 || ms > 60_000) return;
        observe("diagnostic", name, { value: Math.max(50, Math.round(ms / 50) * 50) });
      };
      const navigation = () => timing("navigation", performance.getEntriesByType?.("navigation")?.[0]?.duration);
      if (document.readyState === "complete") navigation();
      else window.addEventListener("load", () => setTimeout(navigation, 0), { once: true });
      if (window.PerformanceObserver?.supportedEntryTypes?.includes("largest-contentful-paint")) {
        try {
          let latest = 0;
          observer.disconnect();
          const lcp = new PerformanceObserver(list => {
            const at = list.getEntries().at(-1)?.startTime;
            if (Number.isFinite(at)) latest = at;
          });
          lcp.observe({ type: "largest-contentful-paint", buffered: true });
          document.addEventListener("visibilitychange", () => {
            if (document.visibilityState !== "hidden") return;
            const at = lcp.takeRecords().at(-1)?.startTime ?? latest;
            timing("largest-paint", at);
            lcp.disconnect();
          }, { once: true });
        } catch { /* Performance APIs vary by browser. */ }
      }
      window.addEventListener("error", () => observe("diagnostic", "script-error", {}), { once: true });
      window.addEventListener("unhandledrejection", () => observe("diagnostic", "rejection", {}), { once: true });
    }
  }
  async function setConsent(allow) {
    if (allow !== true && allow !== false) return false;
    consent = allow;
    if (allow) {
      save("localStorage", "withdraw", null);
      save("localStorage", "consent", "allowed");
      start();
      return true;
    }
    changes++;
    enabled = false;
    controller?.abort();
    clearTimeout(retry);
    queue.length = 0;
    tries = 0;
    const old = visitor || read("localStorage", "visitor") || read("localStorage", "withdraw");
    visitor = active = null;
    save("localStorage", "consent", "denied");
    save("localStorage", "visitor", null);
    save("sessionStorage", "session", null);
    if (!uuid.test(old || "")) return true;
    // Remember only an outstanding revocation when delivery fails.
    save("localStorage", "withdraw", old);
    try {
      const response = await post({ withdraw: true, visitor: old });
      if (response.ok) save("localStorage", "withdraw", null);
      return response.ok;
    } catch { return false; }
  }
  window.AdminPort = Object.freeze({
    setConsent,
    async registerDevice(invite) {
      if (!/^[A-Za-z0-9_-]{43}$/.test(invite)) return false;
      const raw = crypto.getRandomValues(new Uint8Array(32));
      const device = btoa(String.fromCharCode(...raw)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
      try {
        const response = await post({ invite, device });
        if (!response.ok) return false;
        save("localStorage", "device", device);
        active = null;
        save("sessionStorage", "session", null);
        return read("localStorage", "device") === device;
      } catch { return false; }
    },
    forgetDevice() {
      save("localStorage", "device", null);
      save("sessionStorage", "session", null);
      active = null;
    },
    track(value) { if (label.test(value)) record("interaction", value); }
  });
  document.addEventListener("click", event => {
    const target = event.target instanceof Element ? event.target.closest("[data-adminport-event]") : null;
    if (target) window.AdminPort.track(target.dataset.adminportEvent);
  });
  window.addEventListener("pagehide", flush);
  window.addEventListener("storage", event => {
    if (event.key === prefix + "consent" && event.newValue === "denied") void setConsent(false);
  });
  if (read("localStorage", "withdraw")) void setConsent(false);
  if (script.dataset.consent === "managed" && script.dataset.suspended !== "true") {
    consent = read("localStorage", "consent") === "allowed";
  }
  fetch(endpoint, options).then(response => response.ok ? response.json() : null).then(policy => {
    mode = policy?.mode || "disabled";
    ready = true;
    start();
  }).catch(() => { /* Fail closed. */ });
})();
