const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

async function loadArtifactsAt({ web, remotePage, locationHref, baseURI, artifactWebBase }) {
  const src = fs.readFileSync(
    path.resolve(__dirname, "..", "assets", "plugins", "library", "artifacts.js"),
    "utf8",
  );
  const loc = new URL(locationHref);
  const opened = [];
  const sample = {
    id: "art-1",
    title: "Demo",
    updated: "2026-12-12T00:00:00Z",
    url: "http://127.0.0.1:3425/a/art-1/?tab=1#top",
    versions: [
      { n: 2, agent: "page", at: "2026-12-12T00:00:00Z", url: "http://127.0.0.1:3425/a/art-1@2/" },
      { n: 1, agent: "claude", at: "2026-12-11T00:00:00Z", url: "http://127.0.0.1:3425/a/art-1@1/" },
    ],
  };

  function makeEl(tag, cls, text) {
    return {
      tag,
      className: cls || "",
      textContent: text == null ? "" : String(text),
      children: [],
      dataset: {},
      classList: { contains: () => false, toggle: () => {} },
      append(...xs) {
        for (const x of xs) if (x != null) this.children.push(x);
      },
      replaceChildren(...xs) {
        this.children = xs.filter((x) => x != null);
      },
      setAttribute() {},
      querySelector: () => null,
      addEventListener() {},
    };
  }

  const copied = [];
  const sandbox = {
    URL,
    console,
    web,
    remotePage,
    location: { origin: loc.origin, href: loc.href, pathname: loc.pathname },
    document: { baseURI: baseURI || loc.href, querySelector: () => null },
    window: { bootPrefs: artifactWebBase !== undefined ? { artifactWebBase } : {} },
    api: async (name, body) => {
      if (name === "artifacts") return { artifacts: [sample], agents: [] };
      if (name === "open") {
        opened.push(body.url);
        return {};
      }
      return {};
    },
    statusErr: (err) => {
      throw err;
    },
    el: makeEl,
    svg: () => makeEl("svg"),
    t: (s, vars) => (vars ? s.replace(/\{(\w+)\}/g, (_, k) => String(vars[k] ?? "")) : s),
    ago: () => "1m ago",
    stamp: () => "now",
    menuOpener: () => {},
    openRowMenu: (_, acts) => {
      acts.find((a) => a.name === "Copy link").run();
      const earlier = acts.find((a) => a.name === "Earlier versions");
      if (earlier) earlier.run();
    },
    openProtoMenu: (_, opts, current, select) => {
      for (const option of opts) select(option.v);
    },
    closeAgentMenu: () => {},
    copy: (url) => copied.push(url),
    DOTS: "",
    COPY_ICON: "",
    confirmAction: async () => false,
    render: () => {},
  };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  const page = sandbox.artifactsPage();
  const list = makeEl("div", "list art-list");
  const head = makeEl("div", "art-head");
  const search = { closest: (selector) => selector === ".art-head" ? head : null };
  page.mount({ querySelector: (selector) => ({ "#artQ": search, "#artList": list })[selector] });
  await page.open();
  assert.equal(list.children.length, 1);
  const row = list.children[0];
  await row.onclick();
  row.children.find((c) => c.className === "copy art-more").onclick({ stopPropagation() {} });
  return { opened, copied };
}

const proxy = "https://proxy.example.com";
const local = "http://localhost:4310";
const gateway = "http://127.0.0.1:3425";
for (const [name, options, expected] of [
  ["remote with query", {}, proxy + "/magpie"],
  ["index.html with query and hash", { baseURI: proxy + "/magpie/index.html?q=1#tab" }, proxy + "/magpie"],
  ["origin-only base", { artifactWebBase: proxy }, proxy + "/magpie"],
  ["explicit proxy path", { artifactWebBase: proxy + "/other/" }, proxy + "/other"],
  ["different origin", { artifactWebBase: local + "/other" }, proxy + "/magpie"],
  ["invalid remote base", { artifactWebBase: "::" }, proxy + "/magpie"],
  ["root mount", { locationHref: proxy + "/" }, proxy],
  ["forwarded path", { remotePage: false, locationHref: local + "/", artifactWebBase: local + "/magpie" }, local + "/magpie"],
  ["forwarded origin", { remotePage: false, locationHref: local + "/magpie/", artifactWebBase: local }, local + "/magpie"],
  ["invalid local base", { remotePage: false, locationHref: local + "/", artifactWebBase: "::" }, gateway],
  ["desktop", { web: false, remotePage: false, artifactWebBase: proxy + "/magpie/" }, gateway],
]) {
  test("artifact links: " + name, async () => {
    const { opened, copied } = await loadArtifactsAt({
      web: true, remotePage: true, locationHref: proxy + "/magpie/?view=artifacts", ...options,
    });
    const url = expected + "/a/art-1/";
    assert.deepEqual(opened, [url + "?tab=1#top", expected + "/a/art-1@2/", expected + "/a/art-1@1/"]);
    assert.equal(new URL(opened[0]).search, "?tab=1");
    assert.equal(new URL(opened[0]).hash, "#top");
    assert.deepEqual(copied, [url + "?tab=1#top"]);
  });
}
