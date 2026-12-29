import assert from "node:assert/strict";
import test from "node:test";
const { matching } = await import("../web/related.js");
const { default: logs } = await import("./related.cases.mjs");

// related_test.go runs the same cases on what trib serve does.
for (const { name, events, cases } of logs) {
  const all = events.toReversed();
  for (const { about, want } of cases) test(`${name}: ${JSON.stringify(about)}`, () => assert.deepEqual(all.filter(matching(about, all)).map(e => e.n), want));
}
