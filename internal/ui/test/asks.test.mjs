import assert from "node:assert/strict";
import test from "node:test";
import { short, states } from "../web/components/samples.js";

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
  assert.equal(n.title, `Deploying ${short(0)} to production failed`);
  assert.match(n.note, /never answered · production runs /);
});

test("the page leaves out what its headline says already", () => {
  assert.deepEqual(asksOf(states.found()).filter(n => n.said).map(n => n.kind), ["broken"]);
  assert.equal(asksOf(states.deployFailed())[0].said, undefined);
});

test("the Inbox gives the next action or summarizes the investigation", () => {
  const note = data => asksOf(data).find(n => n.key === "headline")?.note;
  const broken = states.broken(), [gate] = broken.stages;
  assert.equal(note(broken), "trib is looking for the cause");
  gate.searches[0].among = 1;
  assert.equal(note(broken), "trib is finding out what broke it");
  gate.searches = [];
  assert.equal(note(broken), "trib doesn’t know yet what broke it");

  const found = states.found();
  assert.equal(note(found), `Fix or revert ${short(1)}.`);
  const search = found.stages[0].searches[0];
  Object.assign(search, { fix_state: "reverted", fix: "not on main anymore" });
  assert.equal(note(found), `trib says ${short(1)} broke it, not on main anymore`);
  Object.assign(search, { fix_state: "blocked", fix: "the check still fails" });
  assert.equal(note(found), `Fix or revert ${short(1)}.`);
  assert.equal(note(states.recheckFailed()), "Fix soak.");
  assert.equal(note(states.silent()), "Look at the machine that runs trib watch.");
  assert.equal(note(states.stopped()), "Look outside the repository.");
  assert.match(note(states.outage()), /^Look for that message/);
});

test("a refused promotion says why", () => {
  const n = asksOf(states.deployRefused()).find(n => n.title.includes("refused"));
  assert.match(n.title, /^Promoting [0-9a-f]{8} to production was refused$/);
  assert.ok(n.note);
});

test("work that the risk hook holds needs somebody, though its pull request is approved", () => {
  const data = states.busy(), ask = asksOf(data).find(n => n.key === "ask pay/refunds");
  assert.equal(ask.why, "Needs somebody from the payments team");
  assert.match(ask.note, /high risk: changes how money is paid back/);
  assert.equal(ask.pull.number, 37);
  const held = data.queue.requests.find(r => r.risk);
  delete held.pull;
  assert.equal(asksOf(data).find(n => n.key === "ask pay/refunds").to, "review");
  // Once the hook is content the work waits for other things, which aren't up to anybody.
  Object.assign(held, { risk: { level: "high" }, reason: "branch-lands-first" });
  assert.equal(asksOf(data).some(n => n.key === "ask pay/refunds"), false);
});

test("a hook that is silent about work needs somebody, after a few minutes", () => {
  const data = states.busy(), held = data.queue.requests.find(r => r.risk), asked = () => asksOf(data).find(n => n.key === "ask pay/refunds");
  Object.assign(held, { risk: undefined, reason: "risk-unknown", why: "trib-hook-owners has yet to say what this needs" });
  assert.match(asked().why, /has yet to say/);
  assert.equal(asked().to, "line");
  held.since = new Date().toISOString();
  assert.equal(asked(), undefined);
});

test("a version that a hook holds needs somebody, unless it only takes time", () => {
  const first = data => asksOf(data)[0];
  assert.equal(first(states.signOff()).why, "Sign-off is missing");
  assert.equal(first(states.refusedByHook()).look, "trouble");
  assert.equal(first(states.signedOff()).promote, "production");
  const data = states.signOff();
  data.stages.at(-1).environment.hooks[0].state = "checking";
  assert.equal(asksOf(data).length, 0);
});
