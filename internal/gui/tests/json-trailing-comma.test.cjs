const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const { test } = require("node:test");

const assets = path.resolve(__dirname, "../assets");

function extractBlock(src, anchor, endAnchor) {
  const start = src.indexOf(anchor);
  assert(start >= 0, `anchor not found: ${anchor}`);
  const end = src.indexOf(endAnchor, start + anchor.length);
  assert(end > start, `end anchor not found: ${endAnchor}`);
  return src.slice(start, end);
}

function loadServersIn() {
  const src = fs.readFileSync(path.join(assets, "plugins/library/client.js"), "utf8");
  const helper = src.includes("function stripTrailingCommas(")
    ? extractBlock(src, "function stripTrailingCommas(", "\n  function serversIn(")
    : "";
  const fn = extractBlock(src, "function serversIn(", "\n  // Key–value rows");
  const ctx = {};
  vm.runInNewContext(`${helper}\n${fn}\nthis.serversIn = serversIn;`, ctx);
  return ctx.serversIn;
}

function loadEnvOf() {
  const src = fs.readFileSync(path.join(assets, "pasteread.js"), "utf8");
  const ctx = { window: {}, respellURL: (u) => u, siteName: () => "example" };
  vm.runInNewContext(src, ctx);
  return ctx.window.envOf;
}

test("serversIn preserves commas inside valid JSON strings while stripping structural trailing commas", () => {
  const serversIn = loadServersIn();

  const valid = JSON.stringify({
    mcpServers: {
      example: {
        command: "sample-mcp",
        args: ["--pattern", "^[a-z,]+$", "--obj", "a,}"],
        env: { LIST: "x,]" },
      },
      remote: {
        url: "https://example.com/mcp",
        headers: { "X-Test": "k, }" },
      },
    },
  });
  const parsed = serversIn(valid);
  assert.equal(parsed?.length, 2);
  assert.deepEqual([...parsed[0].args], ["--pattern", "^[a-z,]+$", "--obj", "a,}"]);
  assert.equal(parsed[0].env.LIST, "x,]");
  assert.equal(parsed[1].headers["X-Test"], "k, }");

  // Mixed: both a comma inside a string AND a real structural trailing comma.
  const relaxed = `{
    "mcpServers": {
      "example": {
        "command": "sample-mcp",
        "args": ["--pattern", "^[a-z,]+$", "--quoted", "a\\",]",],
      },
    },
  }`;
  const relaxedParsed = serversIn(relaxed);
  assert.equal(relaxedParsed?.length, 1);
  assert.deepEqual([...relaxedParsed[0].args], ["--pattern", "^[a-z,]+$", "--quoted", 'a",]']);
});

test("envOf preserves commas inside JSON string values", () => {
  const envOf = loadEnvOf();
  const out = envOf(`{
    "env": {
      "OPENAI_BASE_URL": "https://api.example.com/v1",
      "OPENAI_API_KEY": "sk-test-a,]b,}c",
    },
  }`);
  assert(out, "envOf returned null");
  assert.equal(out.key, "sk-test-a,]b,}c");
});
