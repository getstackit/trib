import assert from "node:assert/strict";
import test from "node:test";

const { approvalOf, pullsShort } = await import("../web/parts/pull.js");

test("a line says that a landed commit had a pull request", () => {
  assert.equal(pullsShort({}), "");
  assert.equal(pullsShort({ pulls: [{ number: 32, approved: ["ann"] }] }), "#32 approved");
  assert.equal(pullsShort({ pulls: [{ number: 32, by: "kim", approved: ["kim"] }] }), "#32 self-approved");
  assert.equal(pullsShort({ pulls: [{ number: 32 }] }), "#32");
  assert.equal(pullsShort({ pulls: [{ number: 32 }, { number: 33 }] }), "2 pull requests");
});

test("approving your own isn’t the same as a review", () => {
  assert.equal(approvalOf({ by: "kim", approved: ["ann", "bo"] }), "approved by ann and bo");
  assert.equal(approvalOf({ by: "kim", approved: ["ann", "kim"] }), "approved by ann and kim");
  assert.equal(approvalOf({ by: "kim", approved: ["kim"] }), "approved by its author, kim");
  assert.equal(approvalOf({ approved: ["kim"] }), "approved by kim");
  assert.equal(approvalOf({ by: "kim" }), "");
});
