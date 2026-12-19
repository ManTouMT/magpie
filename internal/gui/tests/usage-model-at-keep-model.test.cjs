const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const vm = require("node:vm");

const page = fs.readFileSync(path.join(__dirname, "../assets/plugins/usage/page.js"), "utf8");
function section(start, end) {
  const i = page.indexOf(start), j = page.indexOf(end, i);
  assert.ok(i >= 0 && j > i, start);
  return page.slice(i, j);
}

// Run the real rank callback on each redraw and the real Requests cleanup.
function requests(ledProvider, ledModel) {
  const q = { value: "" };
  let pick;
  const noop = () => {};
  const ctx = vm.createContext({
    ledProvider, ledModel, ledQuery: "", ledOffset: 0, ledger: {}, ledReq: null, ledRoute: 0,
    ledSplit: "modelAt", ledMetric: "tokens", ledLine: false, LED_TREND: [], LED_SPLITS: [],
    $: (id) => id === "#ledQ" ? q : { replaceChildren: noop, rail: true },
    slide: noop, ledStyle: noop, drawLedColumns: noop, loadLedger: async () => {},
    drawLedRank: (rank, l, split, metric, picked, fn) => { pick = fn; },
  });
  vm.runInContext(section("const ledLent =", "let ledRouteInfo") +
    section("function ledLeave(", "function ledParams(") +
    section("function drawLedTrend()", "// ---------- the heatmap"), ctx);
  return {
    click() { ctx.drawLedTrend(); pick({ id: "zcode/glm-5.3" }); },
    leave() { ctx.ledLeave(); },
    check(provider, model, query, lent) {
      assert.deepEqual([ctx.ledProvider, ctx.ledModel, ctx.ledQuery, q.value], [provider, model, query, query]);
      assert.deepEqual(Array.from(vm.runInContext("ledLent", ctx)).sort(), lent);
    },
  };
}

for (const end of ["click", "leave"]) {
  test("manual model: " + end, () => {
    const r = requests("", "glm-5.3");
    r.click();
    r.check("zcode", "glm-5.3", "", ["provider"]);
    r[end]();
    r.check("", "glm-5.3", "", end === "click" ? ["provider"] : []);
  });

  test("no manual filters: " + end, () => {
    const r = requests("", "");
    r.click();
    r.check("zcode", "glm-5.3", "glm-5.3", ["model", "provider"]);
    r[end]();
    r.check("", "", "", end === "click" ? ["model", "provider"] : []);
  });

  test("manual provider: " + end, () => {
    const r = requests("zcode", "");
    r.click();
    r.check("zcode", "glm-5.3", "glm-5.3", ["model"]);
    r[end]();
    r.check("zcode", "", "", end === "click" ? ["model"] : []);
  });
}

test("both filters manual", () => {
  const r = requests("zcode", "glm-5.3");
  r.click();
  r.check("zcode", "glm-5.3", "", []);
  r.leave();
  r.check("zcode", "glm-5.3", "", []);
});
