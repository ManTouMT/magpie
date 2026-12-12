const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const vm = require("node:vm");

const source = fs.readFileSync(path.join(__dirname, "../assets/plugins/library/client.js"), "utf8");
const download = source.match(/const download = async \(\) => \{[\s\S]*?\n    \};/)[0];
const origin = "https://proxy.example.com";

for (const [baseURI, mount] of [
  [origin + "/?view=library", ""],
  [origin + "/team/magpie/index.html?view=library#tab", "/team/magpie"],
  [origin + "/my%20app/", "/my%20app"],
  ["https://other.example/app/", "/magpie"],
]) {
  test("extension download from " + baseURI, async () => {
    let request;
    const stop = new Error("stop at fetch");
    await assert.rejects(vm.runInNewContext(download + "\ndownload()", {
      document: { baseURI }, location: new URL(origin + "/magpie/?view=library"), URL,
      fetch(url, opts) {
        request = [new URL(url, baseURI).href, JSON.parse(opts.body).at];
        throw stop;
      },
    }), stop);
    assert.deepEqual(request, [origin + mount + "/api/library/browser/extension", origin + mount]);
  });
}

for (const pathname of ["/team//", "//"]) {
  test("extension download rejects " + pathname + " before fetch", async () => {
    await assert.rejects(vm.runInNewContext(download + "\ndownload()", {
      document: { baseURI: origin + pathname }, location: new URL(origin + "/magpie/"), URL,
      fetch: () => assert.fail("unexpected fetch"),
    }), /Invalid mount path/);
  });
}
