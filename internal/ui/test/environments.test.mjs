import assert from "node:assert/strict";
import test from "node:test";
import { states } from "../web/components/samples.js";

globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { destinations } = await import("../web/environments.js");
const { deploying } = await import("../web/rows.js");
const { held, needsOf } = await import("../web/offers.js");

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

test("apps that come after the same stage don’t need each other", () => {
  const data = states.apps(), [command, shop] = destinations(data);
  assert.deepEqual([command, shop].map(r => [r.stage.name, r.requires.map(s => s.name)]), [["command", ["fast", "soak"]], ["shop", ["fast", "soak"]]]);
  assert.deepEqual([command, shop].map(r => r.offer.from[0].commit), [data.commits[0].sha, data.commits[0].sha]);
  // The shop is behind, and the command doesn’t wait for that.
  assert.equal(held({ ...data, stages: data.stages.map(s => s.name === "shop" ? { ...s, behind: 9 } : s) }, { ...command.stage, environment: { ...command.stage.environment, behind: 12 } }), "");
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

test("Releases names everything that a version needs, and only offers it once the watcher approves", () => {
  for (const passed of [false, true]) {
    const data = states.releaseProof(passed), [production] = destinations(data), e = production.stage.environment;
    assert.equal(production.offer.from.length, passed ? 1 : 0);
    assert.deepEqual(needsOf(e).map(n => [n.name, n.state]), [["A landed change", passed ? "passed" : "waiting"], ["A full check", passed ? "passed" : "running"]]);
    if (!passed) assert.match(production.offer.rest, /passed staging, but still needs a landed change and a full check \(running\)\.$/);
  }
});

test("a hook that names no needs is one itself, and advice isn’t", () => {
  const e = { ready: "a", hooks: [{ name: "sign-off", state: "pending", reason: "Awaiting QA" }, { name: "risk", state: "failed", advisory: true }] };
  assert.deepEqual(needsOf(e), [{ name: "sign-off", state: "waiting", reason: "Awaiting QA" }]);
  assert.deepEqual(needsOf({ ...e, ready: "" }), []);
});

test("a stage that only waits for its own deployment says that once", () => {
  const data = states.deploying(), production = data.stages.find(s => s.name === "production");
  Object.assign(production, { state: "waiting", waiting: "still deploying 00010001" });
  assert.equal(deploying(data, production), true);
  production.environment.promotions = [];
  assert.equal(deploying(data, production), false);
});
