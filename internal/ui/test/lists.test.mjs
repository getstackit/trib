import assert from "node:assert/strict";
import test from "node:test";

// Enough of a page for what the lists draw.
class Node {
  constructor(tag) { Object.assign(this, { tag, className: "", dataset: {}, style: {}, children: [] }); }
  append(...some) { this.children.push(...some); }
  setAttribute() {}
  matches(tag) { return this.tag === tag; }
  get firstElementChild() { return this.children.find(c => c instanceof Node); }
  get textContent() { return this.children.map(c => c.textContent ?? c).join(""); }
}
globalThis.document = { createElement: tag => new Node(tag), createElementNS: (_, tag) => new Node(tag) };
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { listStretch } = await import("../web/views/stretch.js");
const { view } = await import("../web/view.js");
const { groupsOf, lines, matcher, overview } = await import("../web/lists.js");

const first = { name: "codex", session: "thread-A" };
const second = { name: "codex", session: "thread-B" };
const shared = { author: "bot", person: "Ann", agents: [first, second] };
const own = { author: "Ann", agents: [second] };

test("group by person uses the named person or the Git author", () => {
  assert.deepEqual(groupsOf([shared, own], "author"), [["Ann", [shared, own]]]);
});

test("each contributing session gets the work once, with the busiest first", () => {
  const other = { agents: [{ name: "amp", session: first.session }, first, first] };
  assert.deepEqual(groupsOf([shared, own, other], "session"), [
    ["codex · thread-A", [shared, other]],
    ["codex · thread-B", [shared, own]],
    ["amp · thread-A", [other]],
  ]);
});

test("distinguish missing session IDs from missing agent information", () => {
  const unknown = { agents: [{ name: "cursor" }] };
  const groups = new Map(groupsOf([own, unknown, {}], "session"));
  assert.deepEqual(groups.get("cursor (session unknown)"), [unknown]);
  assert.deepEqual(groups.get("No agent recorded"), [{}]);
});

test("find a person's work by tool and partial session ID", () => {
  assert.deepEqual([shared, own, {}].filter(matcher("ann Codex ad-a")), [shared]);
});

test("find what landed by pull request or the start of its hash, but not by letters inside that", () => {
  const landed = { title: "Cache the price list", sha: "0addfee0".repeat(5), author: "sam", pulls: [{ number: 28 }] };
  assert.deepEqual(["#28", "0addfee0", "price sam"].map(text => [landed].filter(matcher(text)).length), [1, 1, 1]);
  assert.deepEqual(["add", "addfee0"].map(text => [landed].filter(matcher(text)).length), [0, 0]);
});

const { landing, piecesOf, stretches } = await import("../web/work.js");
const { states } = await import("../web/components/samples.js");
const { clock, placeHeading } = await import("../web/words.js");

// titles lists the work that is drawn, and folded the lines that open the rest of a stack.
const all = (node, wanted) => !(node instanceof Node) ? [] : wanted(node) ? [node] : node.children.flatMap(c => all(c, wanted));
const isRest = n => n.dataset.key?.startsWith("stack ");
const titles = nodes => nodes.flatMap(n => all(n, c => isRest(c) || c.dataset.key?.startsWith("piece "))).filter(n => !isRest(n)).map(n => n.dataset.key.slice(6));
const folded = nodes => nodes.flatMap(n => all(n, isRest)).map(n => n.firstElementChild.textContent);
const work = (branch, state, more) => ({ branch, title: branch, author: "ann", state, time: new Date().toISOString(), since: new Date().toISOString(), ...more });

// A stack that is being checked, queued, held and handed back, with other work around it, on two runs.
const spread = { branch: "origin/main", stages: [], queue: { together: 2, worker: { checks: [] }, branches: [], requests: [
  work("a", "checking"), work("b", "checking", { on: "a" }), work("c", "waiting", { on: "b" }), work("alone", "waiting"), work("d", "waiting", { on: "c" }),
  work("e", "held", { on: "d", why: "waits" }), work("f", "returned", { on: "e", why: "conflicts with main" }), work("g", "held", { checks: ["vet"], why: "vet failed" })] } };

test("a stretch lists exactly the work that it counts, once", () => {
  for (const [name, data] of [["spread", spread], ...["busy", "urgent", "waiting", "batches"].map(n => [n, states[n]()])]) {
    const pieces = piecesOf(data);
    for (const s of stretches(data, pieces)) {
      const nodes = listStretch(data, s, pieces, "").filter(Boolean), closed = pieces.filter(p => p.state === "closed").map(p => p.name);
      assert.deepEqual(titles(nodes).filter(n => !closed.includes(n)).sort(), s.pieces.map(p => p.name).sort(), `${name}: ${s.name}`);
    }
  }
});

const section = (data, key) => listStretch(data, stretches(data, piecesOf(data)).find(s => s.key === key), piecesOf(data), "").filter(Boolean);
const find = (nodes, name) => nodes.flatMap(n => all(n, c => c.className?.split(" ").includes(name)));

test("a repair has its own owner while the claim lasts", () => {
  const until = new Date(Date.now() + 600000).toISOString(), since = new Date(Date.now() - 14400000).toISOString();
  const returned = repair => {
    const data = { ...spread, queue: { ...spread.queue, requests: [work("topic", "returned", { since, why: "test failed", repair })] } };
    const [p] = piecesOf(data), [row] = find(section(data, "back"), "piece");
    return [row.firstElementChild.textContent, p.forgotten, matcher("codex/42")(p)];
  };
  const active = { request: "a", owner: "codex/42", until, available: false };
  const [summary, forgotten, found] = returned(active);
  assert.ok(summary.includes(`ann · test failed · repair reserved for codex/42 until ${clock(until)}`));
  assert.deepEqual([forgotten, found], [false, true]);
  const [expired, ...rest] = returned({ ...active, until: since, available: true });
  assert.match(expired, /claim expired, available to fix/);
  assert.deepEqual(rest, [true, false]);
  assert.match(returned({ request: "a", available: true })[0], /available to fix/);
  assert.ok(!/available|repair/.test(returned()[0]));
  assert.equal(returned()[1], true);
});

test("closed pull requests stay reachable when there is no work in progress", () => {
  const nodes = section(states.closedOnly(), "drafts");
  assert.equal(nodes[0].textContent, "Closed pull requests");
  assert.deepEqual(titles(nodes), ["cart/total"]);
});

test("collapsed rows wait until asked for, including by a direct link", () => {
  const pieces = piecesOf(states.busy()).filter(p => !p.group);
  const list = () => lines("found", pieces, 2);
  const first = list();
  assert.equal(titles(first).length, 2);
  assert.equal(first.at(-1).firstElementChild.textContent, `Show ${pieces.length - 2} more`);
  for (const key of ["rest found", `piece ${pieces.at(-1).name}`]) {
    view.open.add(key);
    assert.deepEqual(titles(list()), pieces.map(p => p.name));
    view.open.delete(key);
  }
  assert.equal(titles(list()).length, 2);
});

test("a stack crossing the fold counts every visible step once", () => {
  const pieces = piecesOf(spread);
  const shown = lines("found", pieces, 1);
  assert.deepEqual(titles(shown), ["a", "b", "c", "d", "e", "f"]);
  assert.equal(shown.at(-1).firstElementChild.textContent, "Show 2 more");
});

test("a stack is whole where the first of it is, and elsewhere only what is there", () => {
  const steps = nodes => nodes.flatMap(n => all(n, c => /^(piece|step) /.test(c.dataset.key))).map(n => n.dataset.key);
  const queued = { ...spread, queue: { ...spread.queue, together: 64, requests: spread.queue.requests.map(r => r.state === "checking" ? { ...r, state: "waiting" } : r) } };
  const first = section(queued, "line");
  assert.deepEqual(steps(first), ["piece a", "piece b", "piece c", "piece d", "step e", "step f", "piece alone", "piece e"]);
  assert.match(find(first, "stack")[0].textContent, /4 queued, 1 held, 1 handed back/);
  assert.deepEqual(folded(first), []);
  const line = section(spread, "line");
  assert.equal(find(line, "stack").length, 0);
  assert.match(find(line, "by").map(n => n.textContent).join("|"), /step 3 of 6/);
});

test("all work at a glance has every piece once, a stack where all of it is", () => {
  for (const data of [spread, states.busy()]) {
    const pieces = piecesOf(data), show = () => overview(stretches(data, pieces), pieces).filter(Boolean);
    const folded = show().filter(n => n.dataset.key?.startsWith("rest "));
    for (const d of folded) view.open.add(d.dataset.key);
    const listed = show();
    view.open.clear();
    const names = listed.flatMap(n => all(n, c => /^(piece|step) /.test(c.dataset.key))).map(n => n.dataset.key.split(" ")[1]);
    assert.deepEqual(names.sort(), pieces.filter(p => p.state !== "closed").map(p => p.name).sort());
  }
});

test("all work at a glance has its sections in the order of the river", () => {
  for (const data of [spread, states.busy()]) {
    const pieces = piecesOf(data), upper = stretches(data, pieces), names = upper.map(s => s.name);
    const headings = overview(upper, pieces).filter(n => n?.className === "part").map(n => n.textContent);
    assert.ok(headings.length > 1);
    assert.deepEqual(headings, names.filter(n => headings.includes(n)));
  }
});

test("the forecast is only there for what the river doesn’t say", () => {
  const stages = [{ name: "fast", checks: [], timings: [{ by: "land", checks: [{ name: "test", seconds: 120 }] }] }];
  const of = (...requests) => landing({ ...spread, stages, queue: { ...spread.queue, requests } });
  assert.equal(of(work("a", "waiting"), work("b", "waiting")), "", "one run");
  assert.equal(of(work("a", "waiting"), work("b", "waiting"), work("c", "waiting")), "3 pieces of work land in about 4m.");
  assert.equal(of(work("a", "waiting"), work("b", "held", { why: "waits" })), "1 piece of work lands in about 2m.");
  assert.equal(landing(states.busy()), "", "no time is known");
});

test("a long stack folds up what of it is elsewhere", () => {
  const long = { ...spread, queue: { ...spread.queue, requests: Array.from({ length: 10 }, (_, i) => work(`s${i}`, i ? "returned" : "waiting", i ? { on: `s${i - 1}`, why: "waits" } : {})) } };
  assert.deepEqual(folded(section(long, "line")), ["9 more of this stack are handed back"]);
});

test("one predicted batch has its own progress alongside the landing", () => {
  const data = states.batches(), bands = stretches(data, piecesOf(data));
  const [ahead, recovery, landing] = bands.slice(-3);
  assert.deepEqual([ahead.name, recovery.name, landing.name], ["ahead", "recovery", "checking"].map(placeHeading));
  assert.deepEqual(ahead.pieces.map(p => p.run), ["mail"]);
  assert.equal(recovery.pieces.length, 0);
  assert.deepEqual(landing.pieces.map(p => p.run), ["land"]);
  assert.equal(landing.elapsed, "12m");
  assert.equal(landing.note, "2/3 passed");
  assert.match(ahead.batches[0].text, /^0\/3 passed/);
  assert.match(section(data, "ahead")[1].textContent, /on top of 1 change/);
  assert.equal(bands.find(b => b.key === "line").note, "");
});

test("a failed batch is split into parts with no invented check total", () => {
  const data = states.recovery(), pieces = piecesOf(data);
  const [ahead, recovery] = stretches(data, pieces).slice(-3);
  assert.equal(ahead.pieces.length, 0);
  assert.deepEqual(recovery.blocks.map(block => block.map(p => p.run)), [["stock", "stock"], ["search"]]);
  assert.equal(recovery.pieces[0].ring, null);
  assert.match(recovery.batches[0].text, /^1 running · 4m/);
  const listed = listStretch(data, recovery, pieces, "");
  assert.match(listed[1].textContent, /Each landing still needs all required checks/);
  assert.deepEqual(find(listed, "part").map(n => n.textContent.split(" · ")[0]), ["Part 1 1 running", "Part 2 1 passed"]);
});

test("recovery and landing never borrow failures from each other", () => {
  const data = states.recovery();
  data.queue.worker.checks = [{ name: "lint", state: "failed" }];
  data.batchChecks.stock = [{ name: "test", state: "failed" }];
  delete data.batchChecks.search;
  const [recovery, landing] = stretches(data, piecesOf(data)).slice(-2);
  assert.equal(landing.pieces[0].trouble, "lint failed");
  assert.equal(recovery.batches[0].bad, true);
  assert.deepEqual(recovery.pieces.map(p => p.trouble), ["", "", ""]);
  assert.match(recovery.batches[1].text, /^Waiting/);
  data.queue.requests.shift();
  assert.equal(stretches(data, piecesOf(data)).at(-1).bad, false);
});

test("worker backlog and overdue checks suppress the single-run ETA independently", () => {
  const data = states.busy();
  const note = () => stretches(data, piecesOf(data)).at(-1).note;
  assert.equal(note(), "2/3 passed");
  data.queue.worker.pool.waiting = {};
  assert.match(note(), /^lands in about/);
  data.queue.requests[0].since = new Date(Date.now() - 600000).toISOString();
  assert.equal(note(), "2/3 passed");
});

test("batch labels stay centered beside their dots when one run wraps", async () => {
  const { layout } = await import("../web/geometry.js");
  const data = states.recovery(), bands = stretches(data, piecesOf(data));
  const recovery = bands.find(b => b.key === "recovery");
  const plan = layout(190, [{ ...recovery, heading: 40 }]);
  const [a, b, c] = plan.dots;
  assert.ok(a.y < b.y && b.y < c.y);
  assert.deepEqual(plan.bands[0].centers, [(a.y + b.y) / 2, c.y]);
});
