import assert from "node:assert/strict";
import test from "node:test";

globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {} });
const { lastTime, reason } = await import("../web/tests.js");

test("the last failure says when it was, where and for what", () => {
  const time = new Date(2026, 0, 5, 9, 30);
  assert.match(lastTime({ time, on: "linux/arm64", title: "Round totals" }), /^Last on .*5.* on linux\/arm64, for “Round totals”\.$/);
  assert.match(lastTime({ time, commit: "0123456789".repeat(4) }), /, for 01234567\.$/);
  assert.match(lastTime({ time: new Date() }), /^Last at .*:.*\.$/);
});

test("a muted test reports passes and failures let through separately", async () => {
  const { muteProgress } = await import("../web/tests.js");
  assert.equal(muteProgress({ streak: 60, at_least: true }), "At least 60 passes in a row. No failures were let through.");
  assert.equal(muteProgress({ streak: 1, let: 2 }), "1 pass in a row. 2 failures didn’t hold up work.");
});

test("a skipped test gives its reason without what Go prints around it", () => {
  assert.equal(reason("=== RUN   TestRoot\n    trib_test.go:649: needs root\n--- SKIP: TestRoot (0.00s)"), "needs root");
  assert.equal(reason("no database"), "no database");
  assert.equal(reason(undefined), "");
});
