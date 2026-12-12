// Check the nodes pluginMarkdown builds before Temml draws the math.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const vm = require("node:vm");

function el(tag, cls, text = "") {
  return {
    tag, dataset: {}, children: [], textContent: text,
    append(child) {
      this.children.push(child);
      this.textContent += typeof child === "string" ? child : child.textContent;
    },
    querySelectorAll: () => [],
    querySelector: () => null,
  };
}

const window = {};
const assets = process.env.MAGPIE_ASSETS || path.join(__dirname, "../assets");
vm.runInNewContext(fs.readFileSync(path.join(assets, "pluginmd.js"), "utf8"), { window, el });

for (const [input, expected] of [
  ["Plan: $5. Run `$HOME/bin`.", ["Plan: $5. Run ", ["code", "$HOME/bin"], "."]],
  ["`$HOME/bin`", [["code", "$HOME/bin"]]],
  ["Plans: $5 and $10", ["Plans: $5 and $10"]],
  ["$x$`$HOME`$y$", [["math", "x"], ["code", "$HOME"], ["math", "y"]]],
  ["Cost $5. `run` at noon$", ["Cost $5. ", ["code", "run"], " at noon$"]],
]) {
  test(input, () => {
    const [p] = window.pluginMarkdown(input).children;
    assert.deepEqual(p.children.map(n => typeof n === "string" ? n :
      n.dataset.tex ? ["math", n.dataset.tex] : [n.tag, n.textContent]), expected);
  });
}
