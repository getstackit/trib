import assert from "node:assert/strict";
import test from "node:test";

const { paragraphsOf } = await import("../web/parts/message.js");

test("lines that were broken for a terminal belong together", () => {
  assert.deepEqual(paragraphsOf("It shows the date\nif there is one.\n\nNothing else\n--changes.\n"), ["It shows the date if there is one.", "Nothing else --changes."]);
});

test("lists and what is indented keep their lines", () => {
  for (const kept of ["Both:\n- one\n- two", "1. one\n2. two", "Run\n  trib land\n  trib status", "> said\n> so"]) assert.deepEqual(paragraphsOf(kept), [kept]);
  assert.deepEqual(paragraphsOf("- one that\ngoes on\n- two"), ["- one that goes on\n- two"]);
  assert.deepEqual(paragraphsOf(""), []);
});
