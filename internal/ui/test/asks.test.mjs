import assert from "node:assert/strict";
import test from "node:test";
import { states } from "../web/components/samples.js";

globalThis.localStorage ??= { getItem: () => null, setItem() {} };
const { asksOf } = await import("../web/asks.js");
const { idOf } = await import("../web/inbox.js");

const kinds = state => [...new Set(asksOf(states[state]()).map(n => n.kind))];

test("what is broken comes before work, and what can be promoted after it", () => {
  assert.equal(asksOf(states.found())[0].title, "test failed on main");
  assert.deepEqual(kinds("outage"), ["broken", "work"]);
  assert.deepEqual(kinds("found"), ["broken", "ready"]);
  assert.equal(asksOf(states.flaky()).at(-1).key, "flaky");
  assert.deepEqual(asksOf(states.proven()), []);
});

test("a failed deployment says what runs instead", () => {
  const [n] = asksOf(states.deployFailed());
  assert.equal(n.title, "Deploying 00010001 to production failed");
  assert.match(n.note, /never answered · production runs /);
});

test("a newer version of the branch isn't news again, but what is broken is once somebody can fix it", () => {
  const before = states.healthy(), after = states.healthy(), stage = after.stages.findLast(s => s.environment?.ready);
  stage.environment.ready = after.commits[1].sha;
  const ready = d => asksOf(d).filter(n => n.kind === "ready").map(idOf);
  assert.equal(ready(before).length, 1);
  assert.deepEqual(ready(after), ready(before));
  assert.ok(idOf(asksOf(states.found())[0]) !== idOf(asksOf(states.broken())[0]));
});
