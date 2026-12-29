import assert from "node:assert/strict";
import test from "node:test";

const kept = new Map();
globalThis.localStorage = { getItem: k => kept.get(k) ?? null, setItem: (k, v) => kept.set(k, v) };
const { idOf, newOf, read } = await import("../web/inbox.js");

const ask = (name, at, state = "review") => ({ key: `ask ${name}`, pull: { state }, piece: { name, at } });
const names = wanted => newOf(wanted).map(n => n.piece.name);

test("work is new until somebody opens it, and again once it asks for something else", () => {
  kept.clear();
  const a = ask("a", "10:00"), b = ask("b", "11:00");
  assert.deepEqual(names([a, b]), ["a", "b"]);
  read([a, b], idOf(a));
  assert.deepEqual(names([a, b]), ["b"]);
  assert.deepEqual(names([ask("a", "10:00", "changed"), b]), ["a", "b"]);
  assert.deepEqual(names([ask("a", "12:00"), b]), ["a", "b"]);
  read([a, b]);
  assert.deepEqual(names([a, b]), []);
});

test("what has left the inbox is forgotten", () => {
  kept.clear();
  const a = ask("a", "10:00"), b = ask("b", "11:00");
  read([a, b]);
  read([b], idOf(b));
  assert.deepEqual(names([a, b]), ["a"]);
});

test("what the browser kept can be broken", () => {
  for (const v of kept.keys()) kept.set(v, "{");
  assert.deepEqual(names([ask("a", "10:00")]), ["a"]);
});
