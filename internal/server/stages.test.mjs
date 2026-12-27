import assert from "node:assert/strict";
import test from "node:test";

// stages.js imports modules that ask this about the screen.
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { sumOf } = await import("./web/parts/stages.js");

const passed = (name, more) => ({ name, state: "passed", ...more });

test("checks with evidence in the same commit belong together", () => {
  const sum = sumOf([passed("format", { evidence: "a1" }), passed("page", { evidence: "b2" }), passed("test", { evidence: "a1" }), passed("vet", { evidence: "a1" })]);
  assert.deepEqual(sum.from, [{ sha: "a1", names: ["format", "test", "vet"] }, { sha: "b2", names: ["page"] }]);
  assert.equal(sum.note, "none had to run");
  assert.ok(sum.fold);
});

test("checks run at once, so they take as long as the slowest", () => {
  assert.equal(sumOf([passed("vet", { seconds: 12 }), passed("test", { seconds: 104 })]).note, "in 1m 44s");
  assert.equal(sumOf([passed("test", { seconds: 104 }), passed("vet", { reused: true })]).note, "1 ran in 1m 44s");
});

test("what didn’t pass is never only counted", () => {
  const sum = sumOf([passed("a"), passed("b"), passed("c"), passed("d"), { name: "test", state: "failed" }, { name: "soak", state: "running" }]);
  assert.deepEqual(sum.loud.map(c => c.name), ["test", "soak"]);
  assert.equal(sum.passed.length, 4);
});
