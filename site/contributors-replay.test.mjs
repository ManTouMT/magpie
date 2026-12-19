import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";

const src = readFileSync(new URL("./public/contributors-replay.js", import.meta.url), "utf8");
function section(start, end) {
  const a = src.indexOf(start), b = src.indexOf(end, a);
  assert.ok(a >= 0 && b > a);
  return src.slice(a, b);
}

test("the highlighted face owns the overlap until cleared", () => {
  // Exercise the actual draw branch, hover lookup and click listener with
  // two adjacent slots and a translated stage. Skip the animation clock.
  const noop = () => {};
  const sandbox = {
    ctx: new Proxy({}, { get: () => noop }), C: {}, TAU: Math.PI * 2,
    still: { matches: true }, FOUND_REST: .45, face: noop,
    stage: {
      getBoundingClientRect: () => ({ left: 10, top: 20 }),
      addEventListener: (_, cb) => { sandbox.click = cb; },
    },
    location: {}, dragged: false, d: { p: {12: ["", "", "id12"], 13: ["", "", "id13"]} },
    cam: 53, cx: 47, cy: 100, panX: 1, panY: 0,
    cells: [{x: 2, y: 0}, {x: 3, y: 0}], order: [12, 13],
    gridKey: x => x, grid: new Map([[2, [0]], [3, [1]]]),
    atPos: () => [100, 100], fn: 0, now: 1, r: 53 * .44,
  };
  vm.runInNewContext(`
    ${section("let found = -1", ";")}
    let stageRect = null;
    ${section("const under =", "const showTip =")}
    ${section('stage.addEventListener("click"', '// --- the list')}
    this.under = under;
    this.select = i => {
      found = i;
      const hasFound = i >= 0;
      ${section("if (hasFound) {", "ctx.globalAlpha = 1;\n      }")}
    };
  `, sandbox);
  function check(dx, id) {
    const e = {clientX: 110 + dx, clientY: 120, pointerType: "mouse"};
    sandbox.location.hash = "";
    sandbox.click(e);
    assert.equal(sandbox.location.hash, id);
    assert.equal("id" + sandbox.under(e).i, id);
  }
  sandbox.select(12);
  check(0, "id12");
  check(33, "id12");
  check(40, "id13");
  sandbox.select(-1);
  check(33, "id13");
});
