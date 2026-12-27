import assert from "node:assert/strict";
import test from "node:test";
const { againOf, aside, headlineOf, noteOf, outcomeOf, runOf } = await import("./web/runs.js");

// Three pieces of work fail together. The first of them lands by itself, one is broken, and
// the last is tried again later, with nothing to say that it was split off.
let n = 0;
const event = (kind, run, more) => ({ n: ++n, time: new Date(1e12 + n * 1000).toISOString(), kind, run, ...more });
const all = [
  event("work-handed-over", undefined, { branch: "a", title: "A", by: "Ann" }),
  ...["a", "b", "c"].map(branch => event("work-checking", "1", { branch, title: branch.toUpperCase(), base: "base", among: 3 })),
  event("check-skipped", "1", { check: "vet", branch: "a", evidence: "0123456789" }),
  event("check-started", "1", { check: "test", branch: "a" }),
  event("check-started", "1", { check: "slow", branch: "a" }),
  event("check-failed", "1", { check: "test", branch: "a", seconds: 3 }),
  event("run-ended", "1", { branch: "a", state: "split", checks: ["test"], why: "test failed" }),
  event("work-checking", "2", { branch: "a", title: "A", from: "1", base: "base" }),
  event("check-failed", "2", { check: "test", branch: "a", seconds: 3 }),
  event("check-started", "2", { check: "test", branch: "a" }),
  event("check-passed", "2", { check: "test", branch: "a", seconds: 2 }),
  event("check-skipped", undefined, { check: "test", commit: "aa", evidence: "aa" }),
  event("work-landed", "2", { branch: "a", title: "A", commit: "aa" }),
  event("work-checking", "3", { branch: "b", title: "B", from: "1", base: "aa" }),
  event("work-returned", "3", { branch: "b", title: "B", why: "test failed" }),
  event("run-ended", "3", { branch: "b", title: "B", state: "failed", checks: ["test"] }),
  event("work-checking", "4", { branch: "c", title: "C", base: "aa" }),
].reverse();
const of = id => runOf(id, all.filter(e => e.run === id || id === "2" && e.commit === "aa" || id === "1" && !e.run && e.branch), all);

test("a run that failed says what was in it, what failed and where its work went", () => {
  const run = of("1");
  assert.equal(headlineOf(run), "3 together failed test, so trib tried fewer");
  assert.deepEqual(run.work.map(w => w.title), ["A", "B", "C"]);
  assert.deepEqual(run.work.map(w => outcomeOf(w, run)), ["tried again", "tried again", "tried again"]);
  assert.deepEqual(run.into, ["2", "3", "4"]);
  assert.equal(run.base, "base");
  assert.deepEqual(run.checks.map(c => `${c.name} ${noteOf(c)}`), ["vet skipped, evidence in 01234567", "test failed in 3.0s", "slow not finished"]);
});

test("a run that landed keeps how its checks went, whatever the stage says after that", () => {
  const run = of("2");
  assert.equal(headlineOf(run), "Landed A");
  assert.equal(run.from, "1");
  assert.deepEqual(run.checks.map(noteOf), ["failed, then passed in 2.0s"]);
});

test("a check that passed on the same files before didn't run again", () => {
  const steps = [
    event("work-checking", "5", { branch: "d", title: "D" }),
    event("check-skipped", "5", { check: "vet", branch: "d" }),
    event("check-started", "5", { check: "test", branch: "d" }),
    event("check-skipped", "5", { check: "test", branch: "d" }),
  ].reverse();
  assert.deepEqual(runOf("5", steps).checks.map(c => `${c.name} ${c.state}, ${noteOf(c)}`), ["vet passed, had passed already", "test passed, had passed already"]);
});

test("a check that lost its worker says when it started again and why", () => {
  const steps = [
    event("work-checking", "6", { branch: "d", title: "D" }),
    event("check-started", "6", { check: "test", branch: "d" }),
    event("check-interrupted", "6", { check: "test", branch: "d", seconds: 333, worker: "w-1", why: "its worker went quiet" }),
    event("check-started", "6", { check: "test", branch: "d" }),
    event("check-passed", "6", { check: "test", branch: "d", seconds: 66 }),
  ];
  const after = count => runOf("6", steps.slice(0, count).reverse()).checks[0];
  assert.equal(after(3).state, "waiting");
  assert.equal(againOf(after(3).again[0]), "Waits to start again, after 5m 33s: its worker went quiet");
  const { state, again, failed } = after(5);
  assert.deepEqual([state, failed, again.length, again[0].worker, again[0].at], ["passed", 0, 1, "w-1", steps[3].time]);
  assert.match(againOf(again[0]), /^Started again at .+, after 5m 33s: its worker went quiet$/);
});

test("a check that started twice without a word about it started again all the same", () => {
  const steps = [event("check-started", "7", { check: "test", branch: "d" }), event("check-started", "7", { check: "test", branch: "d" })].reverse();
  const [{ state, again }] = runOf("7", steps).checks;
  assert.equal(state, "running");
  assert.match(againOf(again[0]), /^Started again at .+, after 1.0s$/);
});

test("a run that is under way or handed work back says so", () => {
  assert.equal(headlineOf(of("4")), "Checking C");
  assert.equal(headlineOf(of("3")), "B: test failed");
  assert.equal(outcomeOf(of("3").work[0], of("3")), "handed back");
});

test("what happened to work is said apart from its title and branch", () => {
  const title = "Round totals", branch = "cart/total";
  assert.equal(aside("landed: Round totals (cart/total) as 00010001, after 2m", title, branch), "landed as 00010001, after 2m");
  assert.equal(aside("handed back: Round totals (cart/total): test failed", title, branch), "handed back: test failed");
  assert.equal(aside("started: Round totals (cart/total)", title, branch), "started");
  assert.equal(aside("Round totals passed, to land next", title), "passed, to land next");
  assert.equal(aside("soak: 00010001 passed", title, branch), "");
});

test("work that passed in one run and landed in another shows the checks it had, and their time", () => {
  const before = [
    event("run-started", "8", { title: "D", among: 2, branches: ["d", "e"] }),
    ...["d", "e"].map(branch => event("work-checking", "8", { branch, title: branch.toUpperCase() })),
    event("check-skipped", "8", { check: "vet", branch: "d", evidence: "0123456789" }),
    event("check-started", "8", { check: "test", branch: "d", try: 1 }),
    event("check-passed", "8", { check: "test", branch: "d", seconds: 90, try: 1 }),
    event("run-ended", "8", { branch: "d", state: "passed" }),
  ], after = [
    event("run-started", "9", { title: "D", among: 2, branches: ["d", "e"], checked: ["8"] }),
    ...["d", "e"].map(branch => event("work-landed", "9", { branch, title: branch.toUpperCase(), commit: branch, seconds: 125 })),
    event("check-skipped", undefined, { check: "test", commit: "e", evidence: "e" }),
  ], all = [...before, ...after].reverse(), run = runOf("9", after.toReversed(), all);
  assert.equal(headlineOf(run), "Landed 2 together");
  assert.deepEqual(run.checks.map(c => `${c.name} ${noteOf(c)}`), ["test passed in 1m 30s"]);
  assert.deepEqual([run.checked, run.into, run.began, run.seconds], [["8"], [], before[0].time, 9]);
  assert.equal(outcomeOf(run.work[0], run), "landed 2m 5s after it was handed over");
  assert.deepEqual(runOf("8", before.toReversed(), all).into, ["9"]);
});

test("a check that was stopped says after how long and why", () => {
  const steps = [event("check-started", "10", { check: "test", branch: "d" }), event("check-stopped", "10", { check: "test", branch: "d", seconds: 5, why: "vet failed" })].reverse();
  assert.equal(noteOf(runOf("10", steps).checks[0]), "stopped after 5.0s: vet failed");
});

test("hotfixes finish their run and only passes earn a checkmark", async () => {
  const { runIcon } = await import("./web/runs.js");
  const hotfix = event("hotfix-landed", "h", { branch: "fix", title: "Restore checkout", stage: "production" });
  assert.equal(headlineOf(runOf("h", [hotfix])), "Landed Restore checkout");
  assert.equal(runIcon("passed"), "passed");
  for (const state of ["interrupted", "postponed"]) assert.equal(runIcon(state) === "passed", false);
});
