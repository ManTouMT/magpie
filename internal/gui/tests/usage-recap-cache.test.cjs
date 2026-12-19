const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const vm = require("node:vm");

const script = fs.readFileSync(path.join(__dirname, "../assets/plugins/usage/recap.js"), "utf8");

test("recap requests and displays the same cache setting", async () => {
  const numbers = [], names = [], requests = [];
  const ctx = {
    window: {}, ResizeObserver: class { disconnect() {} },
    usageZoneQ: () => "&zone=UTC",
    api: async (url) => {
      const q = new URL(url, "http://localhost/").searchParams;
      requests.push(q.get("cache"));
      const model = { id: q.get("cache") === "1" ? "cached" : "plain", calls: 1, input: 10, output: 1, cache_read: 50, cache_write: 20 };
      return { ...model, year: 2026, from: "2026-01-01", to: "2026-12-19", days: 1, models: [model] };
    },
    el: (tag, cls, text) => {
      if (cls === "name") names.push(text);
      return {
        text,
        append(child) { if (cls === "num") numbers.push(child.text); },
        style: { setProperty() {} }, querySelectorAll: () => [],
      };
    },
    usageTokens: (x) => x.input + x.output + (ctx.usageWithCache ? x.cache_read + x.cache_write : 0),
    fmtN: String, fmtCost: () => "", t: String, icon() {}, openModal() {}, cancelAsk() {},
    $: () => ({ classList: { add() {} } }),
    status: assert.fail,
  };
  vm.runInNewContext(script, ctx);
  for (const cache of [false, true]) {
    ctx.usageWithCache = cache;
    await ctx.window.usageRecap.open();
  }
  assert.deepEqual(requests, ["0", "1"]);
  assert.deepEqual(names, ["plain", "cached"]);
  assert.deepEqual(numbers, ["11", "81"]);

  const pending = ctx.window.usageRecap.open();
  ctx.usageWithCache = false;
  await pending;
  assert.deepEqual(requests.slice(2), ["1", "0"]);
  assert.deepEqual(names.slice(2), ["plain"]);
  assert.deepEqual(numbers.slice(2), ["11"]);
});

function fixture() {
  const buttons = new Map(), requests = [], sheets = [], errors = [];
  const ctx = {
    window: {}, ResizeObserver: class {}, usageWithCache: false,
    usageZoneQ: () => "", t: String, confirmAsk: null,
    api(url) {
      const result = Promise.withResolvers();
      requests.push({ url, ...result });
      return result.promise;
    },
    el(tag, cls, text) {
      const el = { append() {}, querySelectorAll: () => [], classList: { add() {}, remove() {} } };
      if (tag === "button") buttons.set(text, el);
      return el;
    },
    $: () => ({ classList: { add() {} } }),
    openModal(ed) { sheets.push(ed); },
    cancelAsk() { ctx.confirmAsk = null; },
    status(message) { errors.push(message); },
  };
  vm.runInNewContext(script, ctx);
  const click = (key) => buttons.get(key).onclick({ stopPropagation() {} });
  return { ctx, click, requests, sheets, errors };
}

test("recap retries a failed request after a cache change", async () => {
  const { ctx, requests, sheets, errors } = fixture();
  const pending = ctx.window.usageRecap.open();
  ctx.usageWithCache = true;
  requests[0].reject(new Error("obsolete"));
  await new Promise(setImmediate);
  assert.equal(requests[1].url, requests[0].url.replace("cache=0", "cache=1"));
  requests[1].resolve({ year: 2026 });
  await pending;
  assert.equal(sheets.length, 1);
  assert.deepEqual(errors, []);
});

test("closing recap invalidates a pending year switch", async () => {
  const { ctx, click, requests, sheets, errors } = fixture();
  const pending = ctx.window.usageRecap.open();
  requests[0].resolve({ year: 2026, years: [2026, 2025] });
  await pending;
  const switching = click("2025");
  assert.match(requests[1].url, /year=2025/);
  click("Close");
  requests[1].resolve({ year: 2025 });
  await switching;
  assert.equal(ctx.confirmAsk, null);
  assert.equal(sheets.length, 1);
  assert.deepEqual(errors, []);
});

test("a newer year switch supersedes both late results and errors", async () => {
  const { ctx, click, requests, sheets, errors } = fixture();
  const pending = ctx.window.usageRecap.open();
  requests[0].resolve({ year: 2026, years: [2026, 2025, 2024, 2023] });
  await pending;
  const old = click("2025"), failed = click("2024"), latest = click("2023");
  requests[3].resolve({ year: 2023 });
  await latest;
  assert.equal(sheets.length, 2);
  requests[1].resolve({ year: 2025 });
  requests[2].reject(new Error("stale"));
  await Promise.all([old, failed]);
  assert.equal(sheets.length, 2);
  assert.deepEqual(errors, []);
});

test("January fallback retries with the latest cache preference", async () => {
  const { ctx, requests, sheets, errors } = fixture();
  const pending = ctx.window.usageRecap.open();
  const year = ctx.window.usageRecap.yearNow();
  requests[0].resolve({ year, years: [year + 1] });
  await new Promise(setImmediate);
  assert.equal(requests[1].url, "usage/recap?year=" + (year + 1) + "&cache=0");
  ctx.usageWithCache = true;
  requests[1].reject(new Error("old fallback"));
  await new Promise(setImmediate);
  assert.equal(requests[2].url, "usage/recap?year=" + year + "&cache=1");
  requests[2].resolve({ year });
  await pending;
  assert.equal(sheets.length, 1);
  assert.deepEqual(errors, []);
});
