import assert from "node:assert/strict";
import test from "node:test";

// stages.js imports modules that ask this about the screen.
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { lanesOf } = await import("../web/lanes.js");
const { sumOf } = await import("../web/parts/stages.js");

const passed = (name, more) => ({ name, state: "passed", ...more });

test("checks with evidence in the same commit belong together", () => {
  const sum = sumOf([passed("format", { evidence: "a1" }), passed("page", { evidence: "b2" }), passed("test", { evidence: "a1" }), passed("vet", { evidence: "a1" })]);
  assert.deepEqual(sum.from, [{ sha: "a1", names: ["format", "test", "vet"] }, { sha: "b2", names: ["page"] }]);
  assert.deepEqual(sum.ran, []);
});

test("what had passed before or has evidence didn’t have to run", () => {
  const sum = sumOf([passed("test", { seconds: 104 }), passed("vet", { reused: true }), passed("page", { evidence: "b2" })]);
  assert.deepEqual([sum.ran.map(c => c.name), sum.before], [["test"], ["vet"]]);
});

test("what didn’t pass is never only counted", () => {
  const sum = sumOf([passed("a"), passed("b"), passed("c"), passed("d"), { name: "test", state: "failed" }, { name: "soak", state: "running" }]);
  assert.deepEqual(sum.loud.map(c => c.name), ["test", "soak"]);
  assert.equal(sum.passed.length, 4);
});

test("a stage estimates running checks using only successful runs from its own stage", () => {
  const started = new Date(Date.now() - 1000).toISOString();
  const fast = { name: "fast", state: "checking", target: "next", checks: [
    { name: "test", state: "running", started }, { name: "lint", state: "running", started },
  ], timings: [
    { checks: [passed("test", { seconds: 10 })] },
    { checks: [passed("test", { seconds: 30 })] },
    { checks: [{ name: "test", state: "failed", seconds: 300 }, passed("test", { seconds: 0 })] },
    { by: "commit", checks: [passed("test", { seconds: 3 })] },
  ] };
  const soak = { name: "soak", timings: [{ checks: [passed("test", { seconds: 300 }), passed("lint", { seconds: 400 })] }] };
  const [lane] = lanesOf({ stages: [fast, soak], commits: [{ sha: "next" }] });
  assert.match(lane.note, /, usually 20s$/);
});
