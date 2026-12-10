// Run with Node's test runner without a browser: verifies that Routing
// group plan bars, planRest, Tokens estimation and sharedWith include only
// accounts allowed by g.accounts and each active member's pinned account.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const { test } = require("node:test");

const assets = path.resolve(__dirname, "../assets");
const client = fs.readFileSync(path.join(assets, "plugins/routing/client.js"), "utf8");
const app = fs.readFileSync(path.join(assets, "app.js"), "utf8");
const quotaAll = fs.readFileSync(path.join(assets, "quotaall.js"), "utf8");

function extract(src, indent, declaration, end) {
  const start = src.indexOf("\n" + indent + declaration);
  assert(start >= 0, declaration);
  const from = start + 1;
  const stop = src.indexOf(end, from);
  assert(stop > from, "end of " + declaration);
  return src.slice(from, stop + end.length);
}
const fn = (src, indent, name) => extract(src, indent, "function " + name + "(", "\n" + indent + "}");
const lineFn = (name) => extract(client, "  ", "function " + name + "(", " }\n");
const constant = (name, end = ";\n") => extract(client, "  ", "const " + name + " =", end);

const source = [
  extract(client, "  ", "const LEVELS =", "\n"),
  fn(client, "  ", "groupIndexOf"),
  fn(client, "  ", "memberInfoOf"),
  fn(client, "  ", "splitMember"),
  constant("memberAccount", "\n  };"),
  constant("groupAllows", "\n  };"),
  constant("subOf"),
  constant("deciderOf"),
  constant("drawerOf"),
  constant("modelOf", "\n  };"),
  constant("offIn"),
  constant("shownMembers"),
  constant("routedMembers"),
  constant("barMember", ";\n"),
  constant("CREDIT_UNIT"),
  ...[
    "stopping", "planWindow", "barWindow", "groupQuota", "planRest",
    "memberCards", "quotaAccountId", "cardAllowedByMember", "groupProviderCards",
    "windowHours", "planFigure", "creditParts", "wholeCredits", "lapsing",
    "windowTokens", "tokenWindows", "planTokens", "sharedWith", "tokenTip",
  ].map((n) => fn(client, "  ", n)),
  ...["leftOf", "usedUp", "binds"].map(lineFn),
  extract(app, "", "function quotaNoShare(", " }\n"),
  extract(app, "", "const isPool =", ";\n"),
  fn(app, "", "familyWindows"),
  "const WEEK = 7 * 864e5; const ONE_BALANCE = /^([^\\d-]*)(-?\\d[\\d,]*(?:\\.\\d+)?)(\\D*)$/;",
  fn(quotaAll, "", "mergeQuotas"),
  "window.mergeQuotas = mergeQuotas;",
].join("\n");

function loadHarness({ quotas, groupsData, gTokens = {} }) {
  const el = (tag, cls, text) => ({
    tag, cls, text, children: [], dataset: {}, style: {}, title: "",
    append(...nodes) { this.children.push(...nodes); },
  });
  const ctx = vm.createContext({
    window: {},
    el,
    quotas,
    groups: groupsData,
    gTokens,
    groupIndex: null,
    groupRows: new Map(),
    groupIndexTimer: 0,
    GROUP_CACHE_KEEP: 60000,
    keepGroupCaches: () => {},
    firstBy: (xs, key = (x) => x.id) => new Map((xs || []).map((x) => [key(x), x])),
    locale: "en",
    barShort: false,
    t: (s, args = {}) => s.replace(/\{(\w+)\}/g, (_, k) => args[k]),
    spentSay: (w) => w.name,
    winsSay: (ws) => ws.map((w) => w.name).join(", "),
    tipLines: (...s) => s.filter(Boolean).join("\n"),
    winName: (w) => w.name,
    planName: (p) => p,
    quotaText: (w) => `${100 - w.used}% left`,
    resetInText: () => "",
    fmtN: (n) => String(n),
    provById: (id) => ({ id }),
    accountShownOf: (_p, u) => u,
    dayName: (d) => d,
    now: Date.now,
    dateFmt: () => ({ format: () => "" }),
    hourClock: () => ({}),
    clearTimeout,
    setTimeout,
  });
  vm.runInContext(source, ctx, { filename: "production-routing-slice.js" });
  return ctx;
}

function readGroup(ctx, g) {
  ctx.g = g;
  return JSON.parse(vm.runInContext(`JSON.stringify((() => {
    const est = planTokens(g);
    const bars = groupQuota(g);
    const rest = planRest(g, bars);
    return {
      n: est.n, all: est.all, whole: est.whole, left: est.left,
      bars: bars.map((b) => ({ provider: b.dataset.provider, fill: b.children[1].children[0].style.width, text: b.children[2].children[0].text })),
      rest,
      shared: sharedWith(g, est.cards),
    };
  })())`, ctx));
}

test("groupQuota, planTokens, planRest, and sharedWith respect LoginID g.accounts, exclusions, member pinning, and key IDs", () => {
  const reset = new Date(Date.now() + 86400e3).toISOString();
  const idA = "1111222233334444", idB = "5555666677778888";
  const key1 = "aaaa111122", key2 = "bbbb333344";
  const quota = (provider, user, limit, amount, extra = {}) => ({
    provider, user, plan: "Pro", windows: [{ name: "Weekly", unit: "tokens", period: 604800, resetsAt: reset, limit, amount, used: 100 * amount / limit }],
    ...extra,
  });
  const quotas = [
    quota("claude", "alice@example.com", 100, 70, { alias: "Personal" }),
    quota("claude", "bob@example.com", 800, 0, { alias: "Work" }),
    quota("opencode-go", "First Key", 200, 50, { key: key1 }),
    quota("opencode-go", "Second Key", 500, 0, { key: key2 }),
    { provider: "office/codex", name: "ChatGPT · Office", from: "Office", plan: "Plus", user: "remote@example.com",
      windows: [{ name: "Weekly", unit: "tokens", period: 604800, resetsAt: reset, limit: 300, amount: 150, used: 50 }] },
  ];
  const models = [
    { id: "claude/sonnet", name: "Sonnet", provider: "claude", providerName: "Claude" },
    { id: "claude/opus", name: "Opus", provider: "claude", providerName: "Claude" },
    { id: "opencode-go/glm", name: "GLM", provider: "opencode-go", providerName: "OpenCode Go" },
    { id: "office/codex/gpt", name: "GPT", provider: "office", providerName: "Office" },
  ];
  const accounts = {
    claude: [
      { id: "claude/" + idA, name: "Personal", user: "alice@example.com", provider: "claude", account: true },
      { id: "claude/" + idB, name: "Work", user: "bob@example.com", provider: "claude", account: true },
    ],
    "opencode-go": [
      { id: "opencode-go/" + key1, name: "First Key", provider: "opencode-go", key: true },
      { id: "opencode-go/" + key2, name: "Second Key", provider: "opencode-go", key: true },
    ],
  };

  const allowA = {
    id: "allow-a", members: ["claude/sonnet"], accounts: ["claude/" + idA],
    memberInfo: [{ id: "claude/sonnet", ready: true, provider: "claude", name: "Claude" }],
  };
  const excludeB = {
    id: "exclude-b", members: ["claude/sonnet"], accounts: ["claude/!" + idB],
    memberInfo: [{ id: "claude/sonnet", ready: true, provider: "claude", name: "Claude" }],
  };
  const pinA = {
    id: "pin-a", members: ["claude/sonnet#" + idA], accounts: [],
    memberInfo: [{ id: "claude/sonnet#" + idA, ready: true, provider: "claude", name: "Claude", account: "claude/" + idA }],
  };
  const pinB = {
    id: "pin-b", members: ["claude/sonnet#" + idB], accounts: [],
    memberInfo: [{ id: "claude/sonnet#" + idB, ready: true, provider: "claude", name: "Claude", account: "claude/" + idB }],
  };
  const pinAConflict = {
    id: "pin-a-conflict", members: ["claude/sonnet#" + idA], accounts: ["claude/" + idB],
    memberInfo: [{ id: "claude/sonnet#" + idA, ready: true, provider: "claude", name: "Claude", account: "claude/" + idA }],
  };
  const twoMembersUnion = {
    id: "two-union", members: ["claude/sonnet#" + idA, "claude/opus#" + idB], accounts: [],
    memberInfo: [
      { id: "claude/sonnet#" + idA, ready: true, provider: "claude", name: "Claude", account: "claude/" + idA },
      { id: "claude/opus#" + idB, ready: true, provider: "claude", name: "Claude", account: "claude/" + idB },
    ],
  };
  const oneOff = {
    id: "one-off", members: ["claude/sonnet#" + idA, "claude/opus#" + idB], off: ["claude/opus#" + idB], accounts: [],
    memberInfo: [
      { id: "claude/sonnet#" + idA, ready: true, provider: "claude", name: "Claude", account: "claude/" + idA },
      { id: "claude/opus#" + idB, ready: true, provider: "claude", name: "Claude", account: "claude/" + idB },
    ],
  };
  const keyRestricted = {
    id: "key-restricted", members: ["opencode-go/glm"], accounts: ["opencode-go/" + key1],
    memberInfo: [{ id: "opencode-go/glm", ready: true, provider: "opencode-go", name: "OpenCode Go" }],
  };
  const remoteGroup = {
    id: "remote", members: ["office/codex/gpt"], accounts: [],
    memberInfo: [{ id: "office/codex/gpt", ready: true, provider: "office", name: "Office", cards: "office/codex" }],
  };

  const ctx = loadHarness({
    quotas,
    groupsData: {
      models,
      accounts,
      groups: [allowA, excludeB, pinA, pinB, pinAConflict, twoMembersUnion, oneOff, keyRestricted, remoteGroup],
    },
  });

  // Group restriction by LoginID, exclusion, and member pinning to A all yield only Alice (30/100, 30%)
  for (const g of [allowA, excludeB, pinA, oneOff]) {
    const got = readGroup(ctx, g);
    assert.equal(got.n, 1, g.id);
    assert.equal(got.all, 1, g.id);
    assert.equal(got.whole, 100, g.id);
    assert.equal(got.left, 30, g.id);
    assert.equal(got.bars.length, 1, g.id);
    assert.equal(got.bars[0].fill, "30%", g.id);
  }

  // Conflicting member pin (#A) vs group allow (B) has zero usable accounts
  const conflict = readGroup(ctx, pinAConflict);
  assert.deepEqual({ n: conflict.n, all: conflict.all, whole: conflict.whole, left: conflict.left, bars: conflict.bars },
    { n: 0, all: 0, whole: 0, left: 0, bars: [] });

  // Union across two active members (#A and #B) includes both Alice + Bob (830/900, 92%)
  const union = readGroup(ctx, twoMembersUnion);
  assert.equal(union.n, 2);
  assert.equal(union.all, 2);
  assert.equal(union.whole, 900);
  assert.equal(union.left, 830);
  assert.equal(union.bars[0].fill, "92%");

  // Multi-key provider filtered by KeyID counts only key1 (150/200, 75%)
  const keyRes = readGroup(ctx, keyRestricted);
  assert.equal(keyRes.n, 1);
  assert.equal(keyRes.whole, 200);
  assert.equal(keyRes.left, 150);
  assert.equal(keyRes.bars[0].fill, "75%");
  assert.equal(keyRes.shared, 0);

  // Remote card continues to resolve via i.cards
  const rem = readGroup(ctx, remoteGroup);
  assert.equal(rem.n, 1);
  assert.equal(rem.whole, 300);
  assert.equal(rem.left, 150);

  // Disjoint groups (allowA vs pinB alone) do not claim to share accounts
  const ctxDisjoint = loadHarness({
    quotas,
    groupsData: { models, accounts, groups: [allowA, pinB] },
  });
  assert.equal(readGroup(ctxDisjoint, allowA).shared, 0);
  assert.equal(readGroup(ctxDisjoint, pinB).shared, 0);

  // Overlapping groups (allowA and pinA) count as shared
  const ctxOverlap = loadHarness({
    quotas,
    groupsData: { models, accounts, groups: [allowA, pinA] },
  });
  assert.equal(readGroup(ctxOverlap, allowA).shared, 1);
});
