import assert from "node:assert/strict";
import test from "node:test";
import { states } from "../web/components/samples.js";
import { model } from "../web/model.js";
import { below, parse } from "../web/address.js";

test("the same selection groups work differently on a phone and a wide page", () => {
  const data = states.busy(), chosen = parse(below("groups?by=author"));
  const phone = model(data, chosen, [], true, false);
  const desktop = model(data, chosen, [], false, false);
  assert.equal(chosen.show, "groups");
  assert.equal(phone.looked.key, "groups");
  assert.equal(desktop.looked.key, "events");
  assert.ok(phone.sorted && desktop.sorted && phone.by.length);
  chosen.open.add(phone.by[0].key);
  assert.equal(model(data, chosen, [], true, false).group.key, phone.by[0].key);
  chosen.find = "cart";
  const search = model(data, chosen, [], true, false);
  assert.equal(search.looked.key, "search");
  assert.equal(search.sorted, false);
  assert.deepEqual(search.about, {});
});

test("the dashboard follows open work when it moves and resolves short links without rewriting them", () => {
  const data = states.busy(), chosen = parse(below("queued"));
  const branch = model(data, chosen, [], false, false).upper.find(b => b.key === "checking").pieces[0].name;
  chosen.open.add(`piece ${branch}`);
  const moved = model(data, chosen, [], false, false);
  assert.equal(moved.view.show, "checking");
  assert.deepEqual(moved.about, { work: branch });
  assert.equal(chosen.show, "line");
  const sha = data.commits[0].sha;
  const link = parse(below("commits/" + sha.slice(0, 12)));
  assert.deepEqual(model(data, link, [], false, false).about, { commit: sha });
  assert.equal(link.show, "commit " + sha.slice(0, 12));
});

test("a promotion gets its stage from the supplied selection", () => {
  const link = parse(below("promote/production"));
  assert.deepEqual(model(states.busy(), link, [], false, false).about, { stage: "production" });
});
