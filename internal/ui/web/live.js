// @ts-check
// Keep the snapshot current. A stream can open or recover while a poll is
// still reading its response, so only the latest request can publish it.
import { below } from "./address.js";

/**
 * @param {{status: (snapshot: object) => void, session: (ended: boolean) => void,
 *   reached: (time: number) => void, events: Pick<typeof import("./events.js"), "fresh" | "happened">,
 *   draw: () => void, feed: () => void, tick: () => void}} handlers
 */
export function updates({ status, session, reached, events, draw, feed, tick }, {
  connect = () => new EventSource(below("live")),
  request = signal => fetch(below("status.json"), { signal }),
  later = setTimeout, now = Date.now, frame = requestAnimationFrame,
} = {}) {
  let told = null, pending, scheduled, lastPoll;

  // The server may send a snapshot and several events together. Apply each
  // in order, then paint once. A snapshot includes the feed.
  function schedule(paint) {
    if (!scheduled) frame(() => {
      const next = scheduled;
      scheduled = null;
      next();
    });
    if (scheduled !== draw) scheduled = paint;
  }
  const news = () => schedule(feed);

  function listen() {
    const live = connect();
    const on = (kind, act) => live.addEventListener(kind, e => {
      told = now();
      reached(told);
      act?.(e.data);
    });
    on("status", text => {
      const snapshot = JSON.parse(text);
      pending?.abort();
      session(false);
      lastPoll = undefined;
      status(snapshot);
      schedule(draw);
    });
    on("happened", text => {
      events.happened(JSON.parse(text), news);
      news();
    });
    on("ping");
    live.addEventListener("open", () => events.fresh(news));
    live.addEventListener("error", () => {
      if (live.readyState === EventSource.CLOSED) later(listen, 30_000);
    });
  }

  async function poll() {
    if (told === null || now() - told >= 40_000) {
      if (told !== null || lastPoll) events.fresh(news);
      pending = new AbortController();
      const { signal } = pending;
      try {
        const reply = await request(AbortSignal.any([signal, AbortSignal.timeout(150_000)]));
        if (!signal.aborted) {
          session(reply.status === 401);
          if (!reply.ok) throw new Error(String(reply.status));
          const snapshot = await reply.json();
          if (!signal.aborted) {
            reached(now());
            // Like live.go, ignore the time at which the snapshot was taken.
            const { taken, ...content } = snapshot;
            const key = JSON.stringify(content);
            if (lastPoll !== key) {
              lastPoll = key;
              status(snapshot);
              schedule(draw);
            }
          }
        }
      } catch (err) {
        if (!signal.aborted) console.warn("trib: no update:", err);
      }
      pending = null;
    }
    later(() => {
      if (!scheduled) tick();
      return poll();
    }, 3000);
  }

  poll();
  listen();
}
