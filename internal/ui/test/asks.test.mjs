import assert from "node:assert/strict";
import test from "node:test";
import { states } from "../web/components/samples.js";

globalThis.localStorage ??= { getItem: () => null, setItem() {} };
const { asksOf } = await import("../web/asks.js");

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

test("the page leaves out what its headline says already", () => {
  assert.deepEqual(asksOf(states.found()).filter(n => n.said).map(n => n.kind), ["broken"]);
  assert.equal(asksOf(states.deployFailed())[0].said, undefined);
});

test("a refused promotion says why", () => {
  const n = asksOf(states.deployRefused()).find(n => n.title.includes("refused"));
  assert.match(n.title, /^Promoting [0-9a-f]{8} to production was refused$/);
  assert.ok(n.note);
});
