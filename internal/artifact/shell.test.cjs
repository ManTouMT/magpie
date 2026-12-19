const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

// Expose the closure's submit handler in the test only. Exercise the shell's
// real list, SSE and create code without a browser or a live server.
const shell = fs.readFileSync(require.resolve("./shell.js"), "utf8")
  .replace(/}\)\s*$/, "return { startThread, ready: () => loading }; })");

async function commentVersion(pinned, latest, update) {
  let events, created;
  const element = () => ({
    getBoundingClientRect: () => ({}), style: {}, classList: { toggle() {} }, contentWindow: { postMessage() {} },
    appendChild() {}, insertBefore() {}, setAttribute() {}, addEventListener() {},
  });
  const context = {
    document: { documentElement: {},
      getElementById: element, createElement: element, createElementNS: element,
      createTextNode: element, addEventListener() {},
    },
    navigator: { language: "en" },
    location: { pathname: pinned ? "/a/x@1/" : "/a/x/", hash: "" },
    addEventListener() {}, matchMedia: () => ({ matches: false }),
    EventSource: class { constructor() { events = this; } },
    async fetch(path, opts) {
      const body = JSON.parse(opts.body);
      if (body.op === "create") created = body;
      const versions = Array.from({ length: latest }, (_, i) => ({ n: latest - i }));
      return { json: async () => ({ versions, version: latest }) };
    },
  };
  context.window = context;
  const viewer = vm.runInNewContext(shell, context)({
    id: "x", api: "/a/x/_api", version: 1, pinned, src: "/page",
  });
  await viewer.ready();
  if (update) {
    latest = update;
    events.onmessage({ data: JSON.stringify({ version: update }) });
    await viewer.ready();
  }
  await viewer.startThread({}, "check this", false);
  return created.version;
}

test("pinnedComment", async () => assert.equal(await commentVersion(true, 2), 1));
test("pinnedCommentAfterPublish", async () => assert.equal(await commentVersion(true, 2, 3), 1));
test("latestCommentAfterPublish", async () => assert.equal(await commentVersion(false, 1, 2), 2));
