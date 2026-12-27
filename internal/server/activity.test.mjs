import assert from "node:assert/strict";
import test from "node:test";
const { activity, checkText, outcome } = await import("./web/activity.js");

test("a shared run and its retry belong to the right handovers of a reused branch", () => {
  const events = [
    { kind: "work-handed-over", branch: "a", landing: "next" },
    { kind: "work-landed", landing: "first", branch: "a", run: "retry" },
    { kind: "check-passed", run: "retry" },
    { kind: "work-returned", landing: "second", branch: "b", run: "batch" },
    { kind: "check-failed", run: "batch" },
    { kind: "run-started", run: "batch", landings: ["first", "second"] },
    { kind: "work-handed-over", landing: "first", branch: "a" },
  ];
  assert.deepEqual(activity(events).map(it => [it.of, it.steps.length]), [["request next", 1], ["request first", 5], ["request second", 3]]);
  assert.deepEqual(activity(events, true).map(it => it.of), ["request first", "request second"]);
});

test("cleanup folds by day, explicit drops stay and the raw list is unchanged", () => {
  const time = "2026-01-20T14:00:00Z";
  const events = [
    { kind: "branches-deleted", branches: ["a"], time },
    { kind: "work-gone", branch: "a", reason: "branch-deleted", time },
    { kind: "work-dropped", branch: "b", time, n: 3 },
    { kind: "work-dropped", branch: "a", time, n: 2 },
    { kind: "work-landed", branch: "a", time, landing: "l", n: 1 },
  ];
  assert.deepEqual(activity(events).map(it => it.steps[0].kind), ["branches-deleted", "work-dropped", "work-landed"]);
  assert.equal(events.length, 5);
});

test("titles and CLI wording do not determine the status or the duration", () => {
  assert.equal(outcome({ kind: "work-landed", title: "landed", seconds: 487, commit: "012345678" }), "landed as 01234567 · 8m 7s total");
  assert.equal(checkText({ kind: "check-failed", text: "old wording", check: "test", tests: ["Tax"] }), "test failed · Tax");
});

test("a partial batch shows the run once until the work is known", () => {
  const events = [
    { kind: "check-failed", run: "batch", landing: "a" },
    { kind: "run-started", run: "batch", landings: ["a", "b"] },
  ];
  assert.deepEqual(activity(events), [{ of: "run batch", steps: events }]);
  events.push({ kind: "work-handed-over", landing: "b" });
  assert.deepEqual(activity(events), [{ of: "request b", steps: events }]);
  events.push({ kind: "work-handed-over", landing: "a" });
  assert.deepEqual(activity(events).map(it => it.of), ["request a", "request b"]);
});
