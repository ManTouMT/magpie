const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function extractFn(src, marker) {
  const start = src.indexOf(marker);
  assert.notEqual(start, -1, `missing ${marker}`);
  const brace = src.indexOf("{", start);
  let depth = 0;
  let end = -1;
  for (let i = brace; i < src.length; i++) {
    const ch = src[i];
    if (ch === "{") depth++;
    else if (ch === "}") {
      depth--;
      if (depth === 0) {
        end = i + 1;
        break;
      }
    }
  }
  assert.notEqual(end, -1, `unclosed ${marker}`);
  return src.slice(start, end);
}

function loadQuotaAllEnv() {
  const root = path.resolve(__dirname, "..", "assets");
  const appSrc = fs.readFileSync(path.join(root, "app.js"), "utf8");
  const quotaAllSrc = fs.readFileSync(path.join(root, "quotaall.js"), "utf8");

  const familyFn = extractFn(appSrc, "function familyWindows(ws)");
  const poolFn = extractFn(appSrc, "function poolWindows(ws)");

  function makeEl(tag, cls, text) {
    const node = {
      tag,
      className: cls || "",
      textContent: text == null ? "" : String(text),
      children: [],
      dataset: {},
      style: {},
      attrs: {},
      title: "",
      append(...items) {
        for (const it of items) {
          if (it != null) this.children.push(it);
        }
      },
      setAttribute(k, v) {
        this.attrs[k] = v;
      },
      contains() {
        return false;
      },
    };
    return node;
  }

  const sandbox = {
    console,
    Date,
    Math,
    Map,
    Set,
    Array,
    Object,
    Number,
    String,
    RegExp,
    Intl,
    Infinity,
    FAMILY_FIRST: ["Gemini", "Claude"],
    isPool: (w) => Boolean(w.pool && !w.family),
    poolOfModel: (p) => /\d/.test(p || ""),
    el: makeEl,
    svg: () => makeEl("svg"),
    CHEV: "",
    NO_SCROLL: {},
    mode: "app",
    quotaLeft: false,
    countFormat: new Intl.NumberFormat("en-US"),
    t: (s, vars) => (vars ? s.replace(/\{(\w+)\}/g, (_, k) => String(vars[k] ?? "")) : s),
    tipLines: (...xs) => xs.filter(Boolean).join("\n"),
    kept: (_, fallback) => fallback,
    backToReader: () => {},
    $: () => null,
    winName: (w) => w.name,
    planName: (p) => p,
    quotaText: (w) => `${Math.round(w.used)}% used`,
    quotaNoShare: () => false,
    to100: (v) => Math.max(0, Math.min(100, Math.round(v || 0))),
    quotaFill: (w) => Math.max(0, Math.min(100, Math.round(w.used || 0))),
    resetClock: () => "soon",
    tiersText: (w) => (w.tiers || []).map((x) => `${x.name}: ${x.used}%`).join("\n"),
    balanceRepeated: () => false,
    balanceAmount: (_, total) => `$${total}`,
    getSelection: () => "",
    document: { activeElement: null, querySelector: () => null },
    CSS: { escape: (s) => s },
    localStorage: { getItem: () => null, setItem: () => {} },
  };
  sandbox.globalThis = sandbox;
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(`${familyFn}\n${poolFn}\n${quotaAllSrc}`, sandbox);
  return sandbox;
}

function stripItems(box) {
  assert.ok(box, "expected quotaAll strip element");
  return box.children
    .filter((c) => c.className === "quota-all-w")
    .map((c) => ({
      name: c.children[0]?.textContent,
      text: c.children[1]?.textContent,
    }));
}

test("familyWindows keeps separate family rows per plan in multi-plan quota strips", () => {
  const env = loadQuotaAllEnv();
  const cards = [
    {
      provider: "antigravity",
      user: "pro1@example.com",
      plan: "Google AI Pro",
      windows: [{ name: "Gemini 3 Flash", family: "Gemini", used: 100 }],
    },
    {
      provider: "antigravity",
      user: "pro2@example.com",
      plan: "Google AI Pro",
      windows: [{ name: "Gemini 3 Flash", family: "Gemini", used: 100 }],
    },
    {
      provider: "antigravity",
      user: "ultra@example.com",
      plan: "Google AI Ultra",
      windows: [{ name: "Gemini 3 Flash", family: "Gemini", used: 20 }],
    },
  ];

  const usageItems = stripItems(env.quotaAll(cards, "", Infinity));
  const panelItems = stripItems(env.quotaAll(cards, "panel", 3));
  const expected = [
    { name: "Gemini · Google AI Pro", text: "100% used" },
    { name: "Gemini · Google AI Ultra", text: "20% used" },
  ];
  assert.deepEqual(usageItems, expected);
  assert.deepEqual(panelItems, expected);

  const reversed = [cards[2], cards[0], cards[1]];
  const reversedItems = stripItems(env.quotaAll(reversed, "", Infinity));
  assert.deepEqual(reversedItems, [
    { name: "Gemini · Google AI Ultra", text: "20% used" },
    { name: "Gemini · Google AI Pro", text: "100% used" },
  ]);
});

test("familyWindows still folds multiple models within the same plan to the tightest window", () => {
  const env = loadQuotaAllEnv();
  const cards = [
    {
      provider: "antigravity",
      user: "pro1@example.com",
      plan: "Google AI Pro",
      windows: [
        { name: "Gemini 3 Pro", family: "Gemini", used: 40 },
        { name: "Gemini 3 Flash", family: "Gemini", used: 100 },
      ],
    },
    {
      provider: "antigravity",
      user: "pro2@example.com",
      plan: "Google AI Pro",
      windows: [
        { name: "Gemini 3 Pro", family: "Gemini", used: 40 },
        { name: "Gemini 3 Flash", family: "Gemini", used: 100 },
      ],
    },
    {
      provider: "antigravity",
      user: "ultra@example.com",
      plan: "Google AI Ultra",
      windows: [
        { name: "Gemini 3 Pro", family: "Gemini", used: 10 },
        { name: "Gemini 3 Flash", family: "Gemini", used: 20 },
      ],
    },
  ];

  const items = stripItems(env.quotaAll(cards, "", Infinity));
  assert.deepEqual(items, [
    { name: "Gemini · Google AI Pro", text: "100% used" },
    { name: "Gemini · Google AI Ultra", text: "20% used" },
  ]);
});

test("single accounts keep model labels and do not get a summary strip", () => {
  const env = loadQuotaAllEnv();
  const windows = [{ name: "Gemini Flash", family: "Gemini", used: 30 }];
  assert.equal(env.familyWindows(windows), windows);
  assert.equal(env.quotaAll([{ windows }]), null);
  const [family] = env.familyWindows([...windows, { name: "Gemini Pro", family: "Gemini", used: 80 }]);
  assert.equal(family.used, 80);
  assert.equal(family.tiers.length, 2);
});

test("pool windows keep their members and duration order alongside unpooled families", () => {
  const env = loadQuotaAllEnv();
  const member = { name: "Gemini Flash", family: "Gemini", pool: "Gemini" };
  const rows = env.familyWindows([
    member,
    { name: "1 week", pool: "Gemini" },
    { name: "5 hours", pool: "Gemini" },
    { name: "Sonnet", family: "Claude", plan: "Pro", used: 100 },
    { name: "Sonnet", family: "Claude", plan: "Ultra", used: 20 },
  ]);
  assert.deepEqual(Array.from(rows, (w) => w.window || w.plan), ["5 hours", "1 week", "Pro", "Ultra"]);
  assert.deepEqual(Array.from(rows[0].members), [member]);
});
