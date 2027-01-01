// Verify tracker consent transitions without sending traffic to a real site.
const assert = require("node:assert/strict");
const { randomUUID } = require("node:crypto");
const { readFileSync } = require("node:fs");
const { runInNewContext } = require("node:vm");

async function run(mode, action) {
  const sent = [];
  const local = new Map();
  const session = new Map();
  const handlers = {};
  const storage = (map) => ({
    getItem: (key) => map.get(key),
    setItem: (key, value) => map.set(key, value),
    removeItem: (key) => map.delete(key),
  });
  const window = {
    crypto: { randomUUID },
    localStorage: storage(local),
    sessionStorage: storage(session),
    addEventListener: () => {},
  };
  const document = {
    currentScript: {
      src: "https://analytics.example/tracker/v1/tracker.js",
      dataset: { site: randomUUID(), path: "/portfolio" },
    },
    referrer: "https://search.example/path?query=private",
    addEventListener: (name, fn) => { handlers[name] = fn; },
  };
  const fetch = async (_, options) => {
    assert.equal(options.credentials, "omit");
    if (options.method === "POST") sent.push(JSON.parse(options.body));
    return { ok: true, status: 204, json: async () => ({ mode }) };
  };
  runInNewContext(readFileSync("web/tracker.js", "utf8"), {
    window, document, navigator: {}, URL, fetch, location: { origin: "https://site.example" },
    crypto: window.crypto, setTimeout, clearTimeout, AbortController,
  });
  await new Promise(setImmediate);
  await action(window.AdminPort, sent, local, handlers);
}

(async () => {
  await run("external", async (api, sent, local) => {
    assert.equal(sent.length, 0);
    api.track("project-open");
    assert.equal(sent.length, 0);
    await api.setConsent(true);
    await new Promise(setImmediate);
    const first = sent[0];
    assert.equal(first.referrer, "search.example");
    assert.equal(first.events[0].path, "/portfolio");
    assert.equal(first.events[0].name, "page_view");
    assert.ok(first.visitor);
    api.track("project-open");
    await new Promise(setImmediate);
    assert.equal(sent[1].events[0].label, "project-open");
    assert.equal(await api.setConsent(false), true);
    assert.deepEqual(sent[2], { withdraw: true, visitor: first.visitor });
    assert.equal([...local.keys()].some((key) => key.endsWith(":visitor")), false);
    api.track("project-open");
    assert.equal(sent.length, 3);
  });
  await run("session", async (_, sent, local) => {
    assert.equal(sent.length, 1);
    assert.equal(sent[0].consent, false);
    assert.equal(sent[0].visitor, undefined);
    assert.equal(local.size, 0);
  });
  await run("disabled", async (api, sent) => {
    await api.setConsent(true);
    api.track("project-open");
    assert.equal(sent.length, 0);
  });
})().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
