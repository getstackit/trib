import assert from "node:assert/strict";
import test from "node:test";
import { summarize, detail, overview } from "../web/depot.js";

test("only restored builds contribute estimated work, including those shared after a wait", () => {
  assert.deepEqual(summarize([{result: "hit", build_ms: 1234, waited: true, bytes: 10}, {result: "miss", build_ms: 4321}, {result: "hit"}, {result: "fallback"}]),
    { hits: 2, rate: "50%", fallback: 1, together: 1, avoided: 1234, bytes: 10 });
  assert.equal(summarize([{result: "hit"}]).avoided, null);
  assert.equal(overview(), null);
  assert.match(detail({result: "fallback", reason: "unavailable"}), /unavailable/);
  assert.match(detail({result: "hit", waited: true, lookup_ms: 120}), /Waited and restored in 120ms/);
});
