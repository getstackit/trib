import assert from "node:assert/strict";
import test from "node:test";
const { below, parse, root, write } = await import("../web/address.js");
const { names } = await import("../web/names.js");

const sha = "74d9a485df147ac2412d91cc924878a8a2941018";
const looking = change => ({ show: "", track: "", stage: "", commit: "", find: "", feed: "", by: "", me: "", code: "", open: new Set(), unfold: new Set(), ...change });

test("the path says what people look at", () => {
  for (const [change, address] of [
    [{}, ""],
    [{ feed: "problems" }, "?feed=problems"],
    [{ show: "main" }, "history"],
    [{ show: "checking" }, "landing"],
    [{ show: "recovery" }, names.recovery.path],
    [{ show: "workers" }, "workers"],
    [{ show: "tests" }, "tests"],
    [{ show: "stage production" }, "stages/production"],
    [{ show: "environments" }, "releases"],
    [{ show: "releases production" }, "releases/production"],
    [{ show: "rollback production" }, "rollback/production"],
    [{ show: "worker rep 1/b?" }, "workers/rep%201/b%3F"],
    [{ show: "promote", stage: "production" }, "promote/production"],
    [{ show: "line", find: "a b", by: "author", me: "Ann" }, "queued?find=a+b&by=author&me=Ann"],
    [{ show: "line", open: new Set(["piece feat/x", "checks production"]), unfold: new Set(["quiet 1"]) }, "queued?work=feat/x&open=checks+production&unfold=quiet+1"],
  ]) {
    assert.equal(write(looking(change)), address);
    assert.deepEqual(parse(below(address)), looking(change));
  }
});

test("links to what a place was called before still work", () => {
  for (const { path, former } of Object.values(names)) for (const old of former)
    assert.equal(write(parse(below(`${old}?by=author`))), `${path}?by=author`);
});

test("a link to the page of environments leads to the releases", () => {
  assert.equal(write(parse(below("environments"))), "releases");
});

test("a commit is there with the start of its hash", () => {
  assert.equal(write(looking({ show: "promote", stage: "production", commit: sha })), "promote/production/74d9a485df14");
  assert.equal(parse(below("promote/production/74d9a485df14")).commit, "74d9a485df14");
  assert.equal(write(looking({ show: `commit ${sha}` })), "commits/74d9a485df14");
});

test("the code in the drawer is beside what is behind it", () => {
  const other = "0123456789".repeat(4);
  for (const [code, address] of [[sha, "74d9a485df14"], [`${sha}..${other}`, "74d9a485df14..012345678901"], ["feat/x", "feat/x"], ["feat/x..feat/y", "feat/x..feat/y"]])
    assert.equal(write(looking({ show: "main", code })), `history?code=${address}`);
  assert.equal(parse(below("history?code=feat/x..feat/y")).code, "feat/x..feat/y");
});

test("how the page is laid out is not in the address", () => {
  assert.equal(write(looking({ show: "promote", stage: "production", open: new Set(["times", "events", "labels"]) })), "promote/production");
});

test("a landing run is open where its address leads", () => {
  // Links from when a run opened in the list of events.
  const old = parse(below("landing?open=event+run+r2&work=a"));
  assert.deepEqual([old.show, ...old.open], ["run r2", "piece a"]);
  assert.equal(write(parse(below("runs/r2"))), "runs/r2");
});

test("an address that says nothing known leaves it to the page", () => {
  for (const path of ["", "components/whole.html?state=busy", "stages", "promote", "constructor"]) assert.equal(parse(below(path)).show, "");
  assert.ok(root.href.endsWith("/web/"));
});
