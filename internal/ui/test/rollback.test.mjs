import assert from "node:assert/strict";
import test from "node:test";

globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { earlier } = await import("../web/rollback.js");

const commits = ["e", "d", "c", "b", "a"].map(sha => ({ sha }));
// went lists releases, newest first, an hour apart.
const went = (...all) => all.map(([commit, from, more], i) => ({ commit, from, state: "done", ended: new Date(2026, 0, 2, 12 - i).toISOString(), ...more }));
const shas = found => found.map(r => r.commit);

test("what ran before is listed once, the latest first, with how long it ran", () => {
  const found = earlier(went(["d", "c"], ["c", "a"], ["b", "a", { state: "failed" }], ["a", "c"], ["c", "a"], ["a", "z"], ["z", ""]), { running: "d" }, commits);
  assert.deepEqual(shas(found), ["c", "a", "z"]);
  assert.equal(found[0].ran, 3600);
});

test("a version that somebody went back from is a release and not a way back", () => {
  assert.deepEqual(shas(earlier(went(["b", "d"], ["d", "b"], ["b", "a"], ["a", ""]), { running: "b" }, commits)), ["a"]);
  assert.deepEqual(shas(earlier(went(["b", "h2"], ["h2", "h1", { hotfix: true }], ["h1", "b", { hotfix: true }], ["b", "a"], ["a", ""]), { running: "b" }, commits)), ["a"]);
});

test("a hotfix can go back to what it was put on", () => {
  assert.deepEqual(shas(earlier(went(["h2", "h1", { hotfix: true }], ["h1", "b", { hotfix: true }], ["b", "a"]), { running: "h2", hotfix: { base: "b" } }, commits)), ["h1", "b"]);
});
