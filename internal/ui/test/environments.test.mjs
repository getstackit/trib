import assert from "node:assert/strict";
import test from "node:test";
import { states } from "../web/components/samples.js";

globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { destinations } = await import("../web/environments.js");

test("only deployment targets are environments, with each requirement on the way in", () => {
  const data = states.environments();
  const rows = destinations(data);
  assert.deepEqual(rows.map(r => [r.stage.name, r.requires.map(s => s.name)]), [
    ["production", ["uat", "performance"]], ["uat", ["qa"]], ["qa", ["dev"]], ["dev", ["fast", "soak"]],
  ]);
  assert.equal(rows[0].offer.from[0].commit, data.commits[2].sha);
  assert.equal(rows[1].offer.from.length, 0);
  assert.equal(rows[2].offer.from[0].commit, data.commits[0].sha);
  assert.deepEqual(destinations({ ...data, stages: data.stages.slice(0, 2) }), []);
});

test("an external deployment can be reviewed and a rollback leaves the candidate intact", () => {
  const data = states.drift();
  const [prod, staging] = destinations(data);
  assert.equal(staging.stage.environment.running, data.commits[3].sha);
  assert.equal(staging.stage.environment.deploys, undefined);
  assert.equal(staging.offer.from[0].commit, data.commits[0].sha);
  assert.equal(prod.offer.from[0].commit, data.commits[0].sha);
});

test("the production row offers both the hotfix and the branch", () => {
  const [production] = destinations(states.hotfixReady());
  assert.deepEqual(production.offer.from.map(f => f.name), ["hotfix", "main"]);
});

test("Releases shows each condition once, and only offers a candidate after the watcher approves", () => {
  for (const passed of [false, true]) {
    const [production] = destinations(states.releaseProof(passed));
    assert.equal(production.offer.from.length, passed ? 1 : 0);
    const [status, landing, verification] = production.notes;
    assert.match(status, passed ? /proven-landing passed/ : /proven-landing pending/);
    assert.equal(status.includes("Landing passed"), false);
    assert.match(landing, /^Landing passed on /);
    assert.equal(verification, passed ? "Fresh verification passed in fast" : "Fresh verification pending");
  }
});
