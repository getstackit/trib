import assert from "node:assert/strict";
import test from "node:test";
import { resource } from "../web/request.js";

test("superseded requests cannot publish even after returning to the same key", async () => {
  const replies = [], seen = [];
  const answer = resource("Problem ", (url, { signal }) => {
    const reply = Promise.withResolvers();
    replies.push({ ...reply, signal });
    return reply.promise;
  });
  const read = key => answer.load(key, key, () => seen.push(answer.value), key);
  const old = read("A");
  await read("A");
  assert.equal(replies.length, 1);
  const other = read("B"), latest = read("A");
  assert.ok(replies[0].signal.aborted && replies[1].signal.aborted);
  replies[2].resolve(Response.json(3));
  await latest;
  replies[1].reject(new Error("old"));
  replies[0].resolve(Response.json(1));
  await Promise.all([old, other]);
  assert.deepEqual(seen, [3]);
  assert.equal(answer.problem, "");
  const pending = read("B");
  assert.equal(answer.value, null);
  answer.stop();
  replies[3].resolve(Response.json(4));
  await pending;
  assert.equal(answer.loading, false);
  assert.deepEqual(seen, [3]);
});

test("keep the last answer during errors and retry on a later visit", async () => {
  let now = 0, count = 0;
  const answer = resource("Problem ", async () => ++count === 2 ? new Response("oops", { status: 503 }) : Response.json(count), () => now);
  const read = key => answer.load(key, "", () => {});
  await read("one");
  await read("two");
  assert.equal(answer.problem, "Problem oops");
  assert.equal(answer.value, 1);
  await read("two");
  assert.equal(count, 2);
  now += 16_000;
  await read("two");
  assert.equal(answer.value, 3);
  assert.equal(answer.problem, "");
});
