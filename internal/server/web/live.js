// Keep the snapshot current. A stream can open or recover while a poll is
// still reading its response, so only the latest request can publish it.
import { below } from "./address.js";

export function updates({ status, session, reached, events, draw }, {
  connect = () => new EventSource(below("live")),
  request = signal => fetch(below("status.json"), { signal }),
  later = setTimeout, now = Date.now,
} = {}) {
  let told = null, pending;

  function listen() {
    const live = connect();
    const on = (kind, act) => live.addEventListener(kind, e => {
      told = now();
      reached(told);
      act?.(e.data);
      draw();
    });
    on("status", text => {
      const snapshot = JSON.parse(text);
      pending?.abort();
      session(false);
      status(snapshot);
    });
    on("happened", text => events.happened(JSON.parse(text), draw));
    on("ping");
    live.addEventListener("open", () => events.fresh(draw));
    live.addEventListener("error", () => {
      if (live.readyState === EventSource.CLOSED) later(listen, 30_000);
    });
  }

  async function poll() {
    if (told === null || now() - told >= 40_000) {
      if (told !== null) events.fresh(draw);
      pending = new AbortController();
      const { signal } = pending;
      try {
        const reply = await request(AbortSignal.any([signal, AbortSignal.timeout(150_000)]));
        if (!signal.aborted) {
          session(reply.status === 401);
          if (!reply.ok) throw new Error(reply.status);
          const snapshot = await reply.json();
          if (!signal.aborted) {
            status(snapshot);
            reached(now());
          }
        }
      } catch (err) {
        if (!signal.aborted) console.warn("trib: no update:", err);
      }
      pending = null;
    }
    draw();
    later(poll, 3000);
  }

  poll();
  listen();
}
