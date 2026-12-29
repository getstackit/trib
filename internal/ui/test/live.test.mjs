import assert from "node:assert/strict";
import test from "node:test";
import { updates } from "../web/live.js";

function feed(request) {
  const live = new EventTarget(), seen = [], sessions = [], timers = [];
  let time = 100;
  const scheduled = Promise.withResolvers();
  updates({
    status: data => seen.push(data), reached() {}, draw() {},
    session: ended => sessions.push(ended), events: { fresh() {} }, feed() {}, tick() {},
  }, { request, frame: queueMicrotask, connect: () => live, later: f => { timers.push(f); scheduled.resolve(); }, now: () => time });
  return {
    seen, sessions, ready: scheduled.promise,
    send: data => live.dispatchEvent(new MessageEvent("status", { data: JSON.stringify(data) })),
    tick: async ms => { time += ms; await timers.shift()(); },
  };
}

test("a stream supersedes even a poll already reading its body", async () => {
  const body = Promise.withResolvers(), reading = Promise.withResolvers();
  const page = feed(async () => ({ ok: true, json() { reading.resolve(); return body.promise; } }));
  await reading.promise;
  page.send("live");
  body.resolve("old");
  await page.ready;
  assert.deepEqual(page.seen, ["live"]);
});

test("a stalled stream falls back to polling and can recover during a poll", async () => {
  const slow = Promise.withResolvers();
  let polls = 0;
  const page = feed(() => ++polls === 1 ? Promise.resolve(Response.json("first")) : slow.promise);
  await page.ready;
  page.send("live");
  await page.tick(3000);
  assert.equal(polls, 1);
  const pending = page.tick(40000);
  page.send("back");
  slow.resolve(new Response("", { status: 401 }));
  await pending;
  assert.equal(polls, 2);
  assert.deepEqual(page.seen, ["first", "live", "back"]);
  assert.ok(!page.sessions.includes(true));
});

test("heartbeats stay cheap and a burst paints only once", () => {
  const live = new EventTarget(), frames = [], paints = [], events = [];
  let beats = 0;
  updates({
    status() {}, reached() { beats++; }, session() {}, tick() {},
    events: { happened: e => events.push(e) },
    draw: () => paints.push("page"), feed: () => paints.push("feed"),
  }, { request: () => new Promise(() => {}), connect: () => live, frame: f => frames.push(f) });
  const send = (kind, data) => live.dispatchEvent(new MessageEvent(kind, { data: JSON.stringify(data) }));
  send("ping");
  assert.equal(beats, 1);
  assert.equal(frames.length, 0);
  send("happened", 1);
  send("status", { queue: Array(1000).fill("work") });
  send("happened", 2);
  assert.equal(frames.length, 1);
  frames.shift()();
  send("happened", 3);
  frames.shift()();
  assert.deepEqual(events, [1, 2, 3]);
  assert.deepEqual(paints, ["page", "feed"]);
});
