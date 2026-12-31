import assert from "node:assert/strict";
import test from "node:test";
const { activity, checkText, inProgress, livePromotion, outcome } = await import("../web/activity.js");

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
    { kind: "work-landed", branch: "a", time, landing: "l", n: 1 },
  ];
  assert.deepEqual(activity(events).map(it => it.steps[0].kind), ["branches-deleted", "work-dropped", "work-landed"]);
  assert.equal(events.length, 4);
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

test("a promotion stays active after the page switches, until the deployment ends", () => {
  const event = { kind: "promotion-changed", state: "deploying", stage: "production", commit: "abc", id: "second" };
  const promotion = { state: "deploying", id: "second", commit: "abc" };
  const refused = { state: "refused", id: "third", commit: "def" };
  const promotions = [refused, promotion];
  const data = { stages: [{ name: "production", state: "stuck", environment: { running: "abc", promotions } }] };
  assert.equal(inProgress(data, event), true);
  assert.equal(livePromotion(data, event), promotion);
  assert.equal(inProgress(data, { ...event, ...refused }), false);
  assert.equal(inProgress(data, { ...event, id: "first" }), false);
  promotions.splice(1, 0, { ...promotion, state: "done", id: "replacement" });
  assert.equal(inProgress(data, event), false);
});

test("only the current attempt of a check is active, even with a filtered history", () => {
  const time = "2026-01-20T14:00:00Z";
  const check = { name: "test", state: "running", started: time };
  const stage = { name: "fast", state: "checking", target: "abc", checks: [check] };
  const data = { stages: [stage] };
  const event = { kind: "check-started", stage: "fast", commit: "abc", check: "test", time };
  assert.equal(inProgress(data, event), true);
  assert.equal(inProgress(data, { ...event, time: "2026-01-20T13:59:59Z" }), false);
  assert.equal(inProgress(data, { ...event, commit: "before" }), false);
  check.state = "passed";
  assert.equal(inProgress(data, event), false);
  assert.equal(inProgress(data, { ...event, kind: "stage-checking" }), true);
  stage.state = "passed";
  assert.equal(inProgress(data, { ...event, kind: "stage-checking" }), false);
});

test("a landing and a parallel batch track their own runs and checks", () => {
  const requests = [{ state: "checking", run: "main" }, { state: "checking", run: "batch", ahead: 1 }];
  const data = { queue: { requests, worker: { checks: [{ name: "test", state: "passed" }] } },
    batchChecks: { batch: [{ name: "test", state: "running" }] } };
  assert.equal(inProgress(data, { kind: "work-checking", run: "main" }), true);
  assert.equal(inProgress(data, { kind: "run-started", run: "old" }), false);
  const event = { kind: "check-started", check: "test", run: "batch" };
  assert.equal(inProgress(data, event), true);
  assert.equal(inProgress(data, { ...event, run: "main" }), false);
  requests.pop();
  assert.equal(inProgress(data, event), false);
});
