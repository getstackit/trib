import assert from "node:assert/strict";
import test from "node:test";

// Enough of a page for what the list draws.
class Node {
  constructor(tag) { Object.assign(this, { tag, className: "", dataset: {}, style: {}, children: [] }); }
  append(...some) { this.children.push(...some); }
  setAttribute() {}
  matches(tag) { return this.tag === tag; }
  get firstElementChild() { return this.children.find(c => c instanceof Node); }
  get textContent() { return this.children.map(c => c.textContent ?? c).join(""); }
}
globalThis.document ??= { createElement: tag => new Node(tag), createElementNS: (_, tag) => new Node(tag) };
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { leadOf } = await import("../web/landing.js");
const { states } = await import("../web/components/samples.js");
const { listStretch } = await import("../web/views/stretch.js");
const { piecesOf, stretches } = await import("../web/work.js");

const lead = data => {
  const pieces = piecesOf(data), of = pieces.filter(p => p.state === "checking");
  return leadOf(data, pieces, of[0].running, of.length);
};
const slowly = change => { const d = states.landingSlow(); d.stages[0].timings = []; change?.(d); return d; };

test("landing says when all of it lands, as the river does", () => {
  const data = states.landing(), pieces = piecesOf(data), band = stretches(data, pieces).find(s => s.key === "checking");
  assert.match(lead(data), /^All 4 land in about \d+(s|m)$/);
  assert.ok(lead(data).endsWith(band.note.replace("lands", "")), band.note);
});

test("without an estimate it says what it waits for", () => {
  assert.equal(lead(slowly()), "Waiting for test, slower than usual");
  assert.equal(lead(slowly(d => { d.queue.worker.checks.at(-2).typical_seconds = 90; })), "Waiting for test");
});

test("a check that started again is what everything waits for", () => {
  const data = slowly(d => { Object.assign(d.queue.worker.checks.at(-2), { typical_seconds: 90, again: [{ seconds: 333 }] }); });
  assert.equal(lead(data), "Waiting for test, which started again");
});

test("what is in the way goes before any estimate", () => {
  assert.equal(lead(states.landingFailed()), "browsers failed");
  assert.equal(lead(slowly(d => { d.queue.stopped = { checks: ["test"] }; })), "Nothing can land now");
  assert.equal(lead(slowly(d => { d.queue.pause = { landing: { by: "Ann" } }; })), "Paused by Ann");
});

test("a stack is one line, which says what of it is elsewhere", () => {
  const data = states.landing(), pieces = piecesOf(data), drawn = listStretch(data, stretches(data, pieces).find(s => s.key === "checking"), pieces, "");
  const pack = drawn.find(n => n?.dataset?.key?.startsWith("pack "));
  assert.match(pack.firstElementChild.textContent, /Index products by name, brand and the words that people search for.*2 of a stack of 3/);
  assert.match(pack.textContent, /1 more of this stack is queued/);
  assert.equal(drawn.filter(n => n?.dataset?.key?.startsWith("piece ")).length, 2);
});
