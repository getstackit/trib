import assert from "node:assert/strict";
import test from "node:test";
import { holder, needs, piecesOf, standing, stretches, unsteady } from "../web/work.js";
import { act, compare } from "../web/review.js";
import { placeName } from "../web/words.js";

function approvals(branches) {
  const data = { stages: [], queue: { branches: branches.map(([name, on, state = "review"]) =>
    ({ name, on, pull: { state, title: name } })) } };
  return stretches(data, piecesOf(data)).find(s => s.key === "review");
}

test("approvals stay together in dependency order across an approved parent", () => {
  const review = approvals([["top", "middle"], ["other"], ["middle", "base", "approved"], ["base"], ["child", "base", "changed"]]);
  assert.deepEqual(review.stacks.map(group => group.map(p => p.name)), [["base", "top", "child"]]);
  assert.deepEqual(review.pieces.map(p => p.name), ["base", "top", "child", "other"]);
});

test("missing parents and cycles never lose or repeat a review", () => {
  const review = approvals([["a", "b"], ["b", "a"], ["solo", "missing"]]);
  assert.deepEqual(review.pieces.map(p => p.name).sort(), ["a", "b", "solo"]);
});

test("a consolidated review stays separate from individual stacked reviews", () => {
  const member = { branch: "pinned", pr: 3, sha: "abc" };
  const data = { stages: [], queue: {
    requests: [{ branch: "combined", state: "held", why: "pull request #4 waits for approval", reason: "needs-approval", aboutPull: 4,
      pull: { number: 4, state: "review" }, stack: { approval: "pending", members: [member] } }],
    branches: [
      { name: "top", on: "base", pull: { number: 2, state: "review" } },
      { name: "pinned", sha: member.sha, pull: { number: 3, state: "review" } },
      { name: "base", pull: { number: 1, state: "review" } },
    ],
  } };
  const review = stretches(data, piecesOf(data)).find(s => s.key === "review");
  assert.deepEqual(review.blocks.map(group => group.map(p => p.pull.number)), [[1, 2], [4]]);
  assert.deepEqual(review.singles[0].stack.members, [member]);
});

test("a stack knows all of its work and what holds it up, wherever that is", () => {
  const pull = (number, state) => ({ number, state });
  const data = { stages: [], queue: {
    requests: [
      { branch: "base", state: "waiting", title: "Base", pull: pull(1, "approved") },
      { branch: "middle", on: "base", state: "held", why: "pull request #2 waits for approval", reason: "needs-approval", aboutPull: 2, title: "Middle", pull: pull(2, "review") },
    ],
    branches: [{ name: "top", on: "middle", title: "Top" }, { name: "other", title: "Other" }],
  } };
  const [base, middle, top, other] = piecesOf(data);
  assert.deepEqual(base.group, [base, middle, top]);
  assert.equal(other.group, undefined);
  assert.equal(holder(base.group).why, "#2 waits for an approval");
  assert.deepEqual([base, middle, top].map(standing), ["queued", "to approve", "not handed over"]);
  const attention = needs(data, [base, middle, top]);
  assert.deepEqual(attention.map(n => n.piece), [middle]);
  assert.equal(attention[0].why, "Blocks 1 other");
  assert.equal(attention[0].note.includes("stack of"), false);
});

test("what a handed over branch builds on lands with it", () => {
  const data = { stages: [], queue: { requests: [{ branch: "top", on: "base", state: "waiting", title: "Top" }], branches: [{ name: "base", title: "Base" }] } };
  const top = piecesOf(data).find(p => p.name === "top");
  assert.equal(holder(top.group), undefined);
  assert.equal(standing(top.below), "lands with “Top”");
});

test("a hotfix says so before it is handed over and on its way to the branch", () => {
  const now = new Date().toISOString(), data = { branch: "origin/main", stages: [], queue: {
    requests: [{ branch: "trib/hotfix/production", title: "Mend it", state: "waiting", time: now, since: now }, { branch: "hotfix/other", title: "Other", state: "waiting", time: now, since: now }],
    branches: [{ name: "fix/login", title: "Log in again", hotfix: "production", state: "active", commits: 1, time: now }] } };
  assert.deepEqual(piecesOf(data).map(p => p.mends), ["hotfix of production, going to main", "", "hotfix for production"]);
});

test("what people put first is at the left end, and what stands back for it says so", () => {
  const request = (branch, state, more) => ({ branch, title: `The ${branch}`, state, time: new Date().toISOString(), since: new Date().toISOString(), ...more });
  const data = { stages: [], queue: { requests: [
    request("other", "waiting"), request("base", "waiting", { first: { by: "ann", for: "top" } }), request("top", "waiting", { on: "base", first: { by: "ann", why: "it is stuck" } }),
    request("refactor", "held", { why: "it conflicts", way: { branch: "top", title: "The top" } }), request("old", "returned", { why: "conflicts with main", way: { branch: "gone" } })] } };
  const pieces = piecesOf(data), line = stretches(data, pieces).find(s => s.key === "line"), named = n => pieces.find(p => p.name === n);
  assert.deepEqual(line.blocks.map(b => b.map(p => p.name)), [["refactor"], ["base", "top", "other"]]);
  assert.equal(named("top").putFirst, "put first by ann");
  assert.equal(named("base").putFirst, "goes first with “The top”");
  assert.equal(named("refactor").madeWay, "makes way for “The top”");
  assert.equal(named("old").madeWay, "made way for “gone”");
});

test("work that failed says so instead of when it lands", () => {
  const now = new Date().toISOString(), data = (requests, checks) => ({ branch: "origin/main", stages: [{ name: "fast", checks: [], timings: [{ by: "land", checks: [{ name: "test", seconds: 180 }] }] }],
    queue: { requests: requests.map(r => ({ title: r.branch, time: now, since: now, ...r })), worker: { checks } } });
  const seen = (d, key = "checking") => { const pieces = piecesOf(d), s = stretches(d, pieces).find(s => s.key === key); return [s.note, s.bad, ...s.pieces.map(p => p.trouble)]; };
  const run = [{ name: "vet", state: "failed" }, { name: "test", state: "running" }];
  assert.deepEqual(seen(data([{ branch: "a", state: "checking" }], [{ name: "test", state: "running" }])), ["lands in about 3m", false, ""]);
  assert.deepEqual(seen(data([{ branch: "a", state: "checking" }], run)), ["vet failed", true, "vet failed"]);
  assert.deepEqual(seen(data([{ branch: "a", state: "checking" }, { branch: "b", state: "checking" }], run)), ["vet failed", true, "", ""]);
  const aside = data([{ branch: "a", state: "held", checks: ["vet"], why: "vet failed; making sure" }, { branch: "b", state: "checking" }], [{ name: "vet", state: "running" }]);
  assert.deepEqual(seen(aside), ["lands in about 3m", false, ""]);
  assert.deepEqual(seen(aside, "aside"), [placeName("recovery"), true, "vet failed"]);
});

test("a check that is often flaky asks for a person until a day after the last time", () => {
  const ago = hours => new Date(Date.now() - hours * 3600e3).toISOString();
  const flaky = (check, ...hours) => hours.map(h => ({ check, time: ago(h) }));
  const rows = flaky => unsteady({ stages: [{ name: "fast", flaky }] });
  const checks = [...flaky("test", 1, 20, 100, 200), ...flaky("vet", 1, 2), ...flaky("lint", 1, 2, 3, 4)];
  const [row, ...rest] = rows(checks);
  assert.equal(rest.length, 0);
  assert.equal(row.title, "2 flaky checks");
  assert.equal(row.note, "Passed on retry this week · lint 4×, test 3×");
  assert.equal(row.to, "dial first");
  assert.match(rows([...checks, ...flaky("page", 1, 2, 3), ...flaky("build", 1, 2, 3)])[0].note, /page 3×, \+1 more$/);
  assert.deepEqual(rows(flaky("test", 30, 31, 32)), []);
  assert.deepEqual(rows(flaky("test", 1, 2, 200)), []);
  const wanted = needs({ stages: [{ name: "fast", flaky: flaky("test", 1, 2, 3) }], queue: {} }, piecesOf({ stages: [], queue: { branches: [{ name: "a", pull: { state: "review", number: 1 } }] } }));
  assert.deepEqual(wanted.map(n => n.title), [undefined, "test is flaky"]);
});

test("what work waits for goes by the reason and not by the words", () => {
  const state = request => piecesOf({ stages: [], queue: { requests: [{ branch: "a", state: "held", pull: { number: 4, state: "review", by: [] }, ...request }] } })[0].state;
  assert.equal(state({ why: "said in some other way", reason: "needs-approval", aboutPull: 4 }), "review");
  assert.equal(state({ why: "pull request #4 is named here, but this waits for another", reason: "needs-approval", aboutPull: 3 }), "held");
  assert.equal(state({ why: "it builds on b, which lands first", reason: "branch-lands-first" }), "held");
  assert.equal(state({ why: "it builds on b, which lands first" }), "held");
});

test("prior handovers under the same PR are history, not extra stack steps", () => {
  const earlier = { of: "work", state: "held", reason: "newer-commits" };
  const data = { stages: [], queue: { requests: [
    { branch: "base", state: "waiting" },
    { ...earlier, branch: "work@1", on: "base" },
    { ...earlier, branch: "work@2", on: "work@1" },
    { branch: "work", on: "work@2", state: "held", reason: "needs-approval", risk: { approval: "review" }, pull: { number: 57, state: "review" } },
  ] } };
  const work = piecesOf(data);
  assert.equal(work.length, 2);
  assert.equal(work[1].below, work[0]);
  assert.deepEqual(work[1].earlier.map(r => r.branch), ["work@1", "work@2"]);
  delete data.queue.requests[3].pull;
  assert.equal(piecesOf(data).length, 4);
});

test("open a PR for the submitted branch unless one already exists", () => {
  const data = { queue: { forge: { new_pull_url: "https://forge.example/team/repo/compare/main...{branch}?expand=1&title={title}" } } };
  const p = { name: "changes/a#b", title: "A & B", handed: true };
  assert.equal(compare(data, p), "https://forge.example/team/repo/compare/main...changes/a%23b?expand=1&title=A%20%26%20B");
  assert.equal(compare(data, { ...p, pull: { number: 57 } }), "");
  data.queue.forge.new_pull_url = "javascript:alert({branch})";
  assert.equal(compare(data, p), "");
});

test("requests for changes require feedback, stay on the reviewed commit and never post an approval", async () => {
  const target = { request: "id", commit: "current", branch: "work", target: "main", head: "base", pull: 57 };
  const about = JSON.stringify(target), draw = () => {};
  const sent = [];
  const fetch = globalThis.fetch;
  globalThis.fetch = async (url, init) => {
    sent.push([url.pathname.split("/").pop(), JSON.parse(init.body)]);
    return { ok: true };
  };
  const send = (action, feedback, to = about) => act({ do: action, about: to }, feedback, draw);
  try {
    await send("changes");
    await send("confirm");
    await send("send", "   ");
    await send("send", "wrong", JSON.stringify({ ...target, head: "moved" }));
    await send("cancel");
    await send("send", "cancelled");
    assert.deepEqual(sent, []);
    await send("changes");
    await send("send", "  cover the timeout  ");
    await send("send", "repeated");
    assert.deepEqual(sent, [["request-changes", { ...target, feedback: "cover the timeout" }]]);
  } finally {
    globalThis.fetch = fetch;
    await send("cancel");
  }
});

test("the submitter sees feedback on returned work with or without a pull request", () => {
  const why = "ann requested changes to abc12345: add a test";
  for (const pull of [undefined, { number: 57, state: "review" }]) {
    const request = { branch: "work", sha: "abc12345", state: "returned", reason: "changes-requested", why, pull };
    const [piece] = piecesOf({ stages: [], queue: { requests: [request] } });
    assert.equal(piece.state, "back");
    assert.equal(piece.why, why);
  }
});
