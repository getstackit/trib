import assert from "node:assert/strict";
import test from "node:test";

globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const fetch = globalThis.fetch, requests = [];
globalThis.fetch = async url => {
  requests.push(url);
  return Response.json({ stage: "production", releases: [] });
};
const { dayOf, follow, gave, stageOf, sums } = await import("../web/releases.js");
const { follow: followRollback } = await import("../web/rollback.js");
globalThis.fetch = fetch;

const release = more => ({ state: "done", changes: [], removed: [], ...more });

test("a release says what became of it and how much it changed", () => {
  for (const [r, want] of [
    [release({ runs: true, changes: [{}, {}] }), "runs now · 2 changes"],
    [release({ hotfix: true, changes: [{}] }), "hotfix · 1 change"],
    [release({ removed: [{}, {}] }), "went back · took away 2 changes"],
    [release(), "nothing new"],
    [release({ state: "failed", changes: [{}] }), "failed · 1 change"],
    [release({ unknown: "it wasn't known what ran there before" }), ""],
  ]) assert.equal(sums(r), want);
});

test("a release says which version somebody gave it", () => {
  assert.equal(gave(release({ with: { version: "v1.2.0" }, rollout: { given: { package_id: "7", release_url: "https://x" } } })), "version v1.2.0, package id 7");
});

test("releases are under the day that they ended on, wherever midnight is", () => {
  const now = new Date(2026, 0, 1, 0, 30);
  assert.equal(dayOf(new Date(2026, 0, 1, 0, 5), now), "Today");
  assert.equal(dayOf(new Date(2025, 11, 31, 23, 55), now), "Yesterday");
  assert.match(dayOf(new Date(2025, 11, 30, 12), now), /2025/);
});

test("only a stage with an environment has releases", () => {
  const data = { stages: [{ name: "fast" }, { name: "production", environment: {} }] };
  assert.equal(stageOf(data, "releases production"), "production");
  assert.equal(stageOf(data, "releases fast"), "");
  assert.equal(stageOf(data, "releases gone"), "");
  assert.equal(stageOf(data, "stage production"), "");
});

test("release and rollback history refresh when the deployment behind a refusal changes", async () => {
  const deployment = { id: "deployment", commit: "a", state: "deploying", why: "building" };
  const environment = { running: "b", promotions: [deployment] };
  const data = { stages: [{ name: "production", environment }] };
  const refresh = update => update("production", data, () => {});
  await refresh(follow);
  await refresh(followRollback);
  assert.equal(requests.length, 2);

  environment.promotions.unshift({ id: "refusal", state: "refused" });
  await refresh(follow);
  await refresh(followRollback);
  assert.equal(requests.length, 2);

  deployment.why = "publishing";
  await refresh(follow);
  assert.equal(requests.length, 3);

  deployment.state = "done";
  await refresh(follow);
  await refresh(followRollback);
  assert.equal(requests.length, 5);
});

test("a release says which package it had", () => {
  assert.equal(gave({}), "");
  assert.equal(gave({ rollout: { given: { release_url: "https://x", package_version: "1.4", package_digest: `sha256:${"ab".repeat(32)}` } } }), "package digest abababab, package version 1.4");
});
