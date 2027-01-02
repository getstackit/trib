import assert from "node:assert/strict";
import test from "node:test";
import { states } from "../web/components/samples.js";
import { across, matchesIn, snapshot } from "../web/search.js";

const name = "shop", base = new URL("https://host.example/p/shop/");

test("search links to available pages, work and commits within the right project", () => {
  const page = snapshot(states.busy());
  const results = text => matchesIn(name, base, page, text);
  const pages = results("").map(r => r.label);
  assert.ok(pages.includes("History") && pages.includes("Releases") && !pages.includes("Depot"));
  assert.equal(results("SHOP hist")[0].href, base + "history");
  assert.equal(results("production")[0].href, base + "stages/production");
  assert.ok(results("cart").some(r => r.href === base + "handed-back?work=cart/rows"));
  const hash = page.data.commits[0].sha.slice(0, 12);
  assert.equal(results(hash).find(r => r.group === "Commits").href, base + "commits/" + hash);
});

test("project search reuses snapshots, encodes queries and keeps work when event lookup fails", async () => {
  const requests = [];
  const fetch = globalThis.fetch;
  globalThis.fetch = async url => {
    requests.push(url.href);
    if (url.pathname.endsWith("status.json")) return Response.json(states.busy());
    if (url.searchParams.get("find") === "cart") return new Response(null, { status: 503 });
    return Response.json({ events: [{ text: "a&b", n: 88 }] });
  };
  const cache = new Map(), found = [];
  const look = text => across([{ name, base }], text, new AbortController().signal, (rows, failed) => found.push({ rows, failed }), cache);
  try {
    await look("a&b");
    await look("cart");
  } finally {
    globalThis.fetch = fetch;
  }
  assert.deepEqual(requests, [base + "status.json", base + "events.json?find=a%26b", base + "events.json?find=cart"]);
  assert.equal(found[0].rows[0].href, base + "events?find=n:88");
  assert.equal(found[1].failed, true);
  assert.ok(found[1].rows.some(r => r.group === "Work"));
});

test("an abandoned search cannot add results to a newer one", async () => {
  const request = new AbortController();
  const fetch = globalThis.fetch;
  globalThis.fetch = async () => {
    request.abort();
    return Response.json({ events: [{ n: 2, text: "stale" }] });
  };
  try {
    await across([{ name, base, data: states.busy() }], "cart", request.signal, () => { throw new Error("stale results"); }, new Map());
  } finally {
    globalThis.fetch = fetch;
  }
});
