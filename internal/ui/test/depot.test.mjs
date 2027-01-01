import assert from "node:assert/strict";
import test from "node:test";
import { summarize, detail, overview, transfers } from "../web/depot.js";

test("only restored builds contribute estimated work, including those shared after a wait", () => {
  assert.deepEqual(summarize([{result: "hit", build_ms: 1234, waited: true, bytes: 10}, {result: "miss", build_ms: 4321}, {result: "hit"}, {result: "fallback"}]),
    { hits: 2, rate: "50%", fallback: 1, together: 1, avoided: 1234, bytes: 10, reused: 0, sent: 0 });
  assert.equal(summarize([{result: "hit"}]).avoided, null);
  assert.equal(overview(), null);
  assert.match(detail({result: "fallback", reason: "unavailable"}), /unavailable/);
  assert.match(detail({result: "hit", waited: true, lookup_ms: 120}), /Waited and restored in 120ms/);
});

test("restoring a tool cache does not imply the command was skipped", () => {
  assert.equal(detail({pack: "node", result: "hit", lookup_ms: 12}), "Node.js cache restored in 12ms");
  assert.equal(detail({pack: "node", result: "hit", local: true}), "Node.js cache reused on this worker");
  assert.equal(detail({pack: "node", result: "hit", previous: true, lookup_ms: 12}), "Node.js cache from a previous commit restored in 12ms");
  assert.equal(detail({pack: "go", result: "miss", reason: "cold"}), "Go cache · cold");
});

test("snapshot restores include worker parts and count uploads on both hits and misses", () => {
  const previous = {result: "hit", previous: true, bytes: 1024, reused_bytes: 2097152, sent_bytes: 42};
  const cold = {result: "miss", sent_bytes: 1024};
  assert.equal(transfers(previous), "1 KiB downloaded · 2.0 MiB reused on worker · 42 B uploaded");
  assert.equal(transfers(cold), "1 KiB uploaded");
  assert.equal(transfers({result: "miss", bytes: 1024}), "1 KiB");
  const totals = summarize([previous, cold, {result: "fallback", reused_bytes: 5}]);
  assert.equal(totals.bytes, 2098176);
  assert.equal(totals.reused, 2097152);
  assert.equal(totals.sent, 1066);
  assert.equal(totals.avoided, null);
});
