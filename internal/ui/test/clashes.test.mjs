import assert from "node:assert/strict";
import test from "node:test";
const { clashes } = await import("../web/components/clashes.js");

const none = { allowed: new Set() };
const named = found => found.map(f => f.match(/“\.(.+?)”/)[1]);

test("a name that one file styles everywhere and another one uses is a clash", () => {
  // This hid all code in the drawer.
  const charts = ".bar { height: 100%; }", drawer = ".drawer .bar { position: sticky; }";
  const [found, ...more] = clashes({ "page.css": charts, "parts/code.css": drawer }, none);
  assert.ok(found.includes("page.css styles “.bar”") && found.includes("parts/code.css uses"), found);
  assert.equal(more.length, 0);
  for (const everywhere of [".bar:hover > b {}", ".x, .bar {}", "@media (width > 1px) { .bar {} }", ".bar:not(:has(.x)) i {}", ".bar::before {}"])
    assert.deepEqual(named(clashes({ a: everywhere, b: drawer }, none)).filter(n => n === "bar"), ["bar"], everywhere);
});

test("what only counts in one place is no clash", () => {
  for (const inPlace of ["#log .bar {}", ".log .bar {}", ".bar.wide {}", "i:not(.bar) {}", "/* .bar {} */", "i { margin: .5rem; }"])
    assert.deepEqual(clashes({ a: inPlace, b: ".drawer .bar {}" }, none), [], inPlace);
  assert.deepEqual(clashes({ a: ".bar {} .log .bar {}" }, none), []);
});

test("names can be shared on purpose, for as long as they are", () => {
  const allowed = new Set(["bar"]);
  assert.deepEqual(clashes({ a: ".bar {}", b: "#x .bar {}" }, { allowed }), []);
  assert.deepEqual(named(clashes({ a: ".bar {}", b: "" }, { allowed })), ["bar"]);
});

test("another page looks only at its own file", () => {
  const sheets = { a: ".bar {} .fold {}", b: "#x .bar {}", host: "#y .fold {}" };
  assert.deepEqual(named(clashes(sheets, { ...none, only: "host" })), ["fold"]);
});
