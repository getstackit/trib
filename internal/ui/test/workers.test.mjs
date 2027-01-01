import assert from "node:assert/strict";
import test from "node:test";
class Node {
  constructor() { Object.assign(this, { className: "", style: { setProperty() {} }, dataset: {}, children: [] }); }
  setAttribute(name, value) { this[name] = value; }
  append(...some) { this.children.push(...some); }
  get textContent() { return this.children.map(c => c.textContent ?? c).join(""); }
}
globalThis.document ??= { createElement: () => new Node(), createElementNS: () => new Node() };
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { explain, isSlow, namesOf, usualOf, view, viewOne } = await import("../web/workers.js");

const ago = seconds => new Date(Date.now() - seconds * 1000).toISOString();
const runs = (name, ...seconds) => ({ name, timings: seconds.map(s => ({ checks: [{ name: "test", state: "passed", seconds: s }, { name: "lint", state: "failed", seconds: 1 }] })) });
const data = { stages: [runs("fast", 100, 120, 110), runs("soak", 900)] };
data.stages[0].timings.push(...[5, 5, 5, 5].map(s => ({ by: "commit", checks: [{ name: "test", state: "passed", seconds: s }] })));
const job = (check, kind, seconds) => ({ check, kind, since: ago(seconds) });

test("what is usual comes from runs of the same kind on workers that passed", () => {
  assert.equal(usualOf(data, job("test", "fast", 0)), 110);
  assert.equal(usualOf(data, job("test", "soak", 0)), 900);
  assert.equal(usualOf(data, job("lint", "fast", 0)), 0);
});

test("a job is slow far past its usual time, and never if that isn't known", () => {
  assert.equal(isSlow(data, job("test", "fast", 190)), false);
  assert.equal(isSlow(data, job("test", "fast", 230)), true);
  assert.equal(isSlow(data, job("lint", "fast", 9000)), false);
});

test("workers go by the end of their name only if that tells them apart", () => {
  const called = (...names) => [...namesOf(names.map(name => ({ name }))).values()];
  assert.deepEqual(called("rep-1-aaa", "rep-1-bbb"), ["aaa", "bbb"]);
  assert.deepEqual(called("a-1", "b-1"), ["a-1", "b-1"]);
  assert.deepEqual(called("rep-1-aaa"), ["rep-1-aaa"]);
});

test("squares explain themselves, and not once their worker is gone", () => {
  const pool = { workers: [{ name: "w-1", most: 2, take: {}, jobs: [job("test", "fast", 65)] }], waiting: { fast: 3 }, next: [job("vet", "fast", 5)] };
  const of = key => explain({ ...data, commits: [], queue: { worker: { pool } } }, key)?.map(n => n.textContent);
  assert.deepEqual(of("worker w-1").slice(0, 2), ["w-1 1 of 2 busy", "test 1m 5s, usually 1m 50s · work about to land"]);
  assert.deepEqual(of("waiting"), ["3 checks wait for a worker", "vet 5.0s · work about to land", "and 2 more"]);
  assert.equal(of("worker w-2"), undefined);
});

test("on-demand workers have no fixed places and keep their own results", () => {
  const pool = { workers: [], on_demand: [{ name: "cloud", installed: true,
    done: [{ ...job("deploy", "live", 25), state: "failed", unanswered: true, seconds: 15 }] }, { name: "another", installed: false }] };
  const d = { ...data, commits: [], queue: { worker: { pool } } };
  const text = nodes => nodes.filter(Boolean).map(n => n.textContent).join(" ");
  assert.match(text(view(d)), /On demand.*cloud.*deploy.*no result.*Adapter missing/);
  assert.equal(/places busy|No workers are connected/.test(text(view(d))), false);
  assert.match(text(viewOne(d, "on-demand/cloud")), /Worker cloud.*Ran before.*deploy.*no result/);
});

test("workers show their type in the list and details", () => {
  const worker = { name: "node", on: "linux/amd64", take: { fast: 1 }, most: 1 };
  const pool = { workers: [worker], on_demand: [{ name: "cloud", installed: true }] };
  const d = { ...data, commits: [], queue: { worker: { pool } } };
  const text = nodes => nodes.filter(Boolean).map(n => n.textContent).join(" ");
  assert.match(text(view(d)), /Connected.*node.*On demand.*cloud/);
  assert.match(text(viewOne(d, "node")), /Connected · linux\/amd64/);
  assert.match(text(viewOne(d, "on-demand/cloud")), /On demand Running/);
});

test("deployments contribute jobs to both worker views without adding connected places", () => {
  const pool = { workers: [], on_demand: [{ name: "cloud", observed: true,
    jobs: [{ ...job("Programs", "release", 12), step: "Build archives", url: "https://example.com/build" }],
    queued: [job("Install", "release", 7)] }] };
  const d = { ...data, commits: [], queue: { worker: { pool } } };
  for (const nodes of [view(d), viewOne(d, "on-demand/cloud")]) {
    const text = nodes.filter(Boolean).map(n => n.textContent).join(" ");
    assert.match(text, /1 running · 1 queued.*Programs for release.*Build archives.*Install for release.*queued/);
    assert.equal(/places busy|Adapter missing/.test(text), false);
  }
});

test("deployment jobs link to their logs and stop counting time when a promotion ends", async () => {
  const { deploymentJobs, jobLink } = await import("../web/deployment.js");
  assert.equal(jobLink("Install", "https://example.com/job").href, "https://example.com/job");
  assert.equal(jobLink("Install", "javascript:alert(1)"), null);
  const jobs = [{ name: "Build", state: "passed", started: ago(50), ended: ago(40) },
    { name: "Install", state: "running", step: "Verify", started: ago(27) }];
  assert.match(deploymentJobs({ jobs }).textContent, /Buildpassed10sInstallrunning · Verify27s/);
  const ended = deploymentJobs({ jobs, ended: ago(10) }).textContent;
  assert.match(ended, /last seen running/);
  assert.equal(/27s/.test(ended), false);
});

test("work that nobody takes is only trouble once no worker is on its way", async () => {
  const { untaken } = await import("../web/workers.js"), pool = { workers: [{ name: "a" }], no_taker: ["soak"] };
  assert.deepEqual(untaken(pool), ["soak"]);
  assert.deepEqual(untaken({ ...pool, wanted: 1 }), ["soak"]);
  assert.deepEqual(untaken({ ...pool, wanted: 3 }), []);
  assert.deepEqual(untaken({ ...pool, workers: [] }), []);
});

test("a worker uses the median of its stage or falls back to other stages", () => {
  const stages = [runs("fast", 10, 30), runs("soak", 90), runs("release")];
  stages[0].timings.push({ by: "commit", checks: [{ name: "test", state: "passed", seconds: 1 }] });
  stages[2].timings.push({ by: "commit", checks: [{ name: "test", state: "passed", seconds: 100 }] });
  assert.equal(usualOf({ stages }, job("test", "fast", 0)), 20);
  assert.equal(usualOf({ stages }, job("test", "release", 0)), 30);
  assert.equal(usualOf({ stages }, job("test", undefined, 0)), 30);
});
