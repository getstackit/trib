// The whole page uses this instead of a server stream. A check's output
// has its own stream, which should never receive dashboard updates.
import { drawn } from "./drawn.js";

let stream, snapshot;

export function connect(data) {
  snapshot = data;
  globalThis.EventSource = class extends EventTarget {
    constructor(url) {
      super();
      if (url.pathname.endsWith("/live")) stream = this;
    }
  };
}

export function update(changes) {
  snapshot = { ...snapshot, ...changes };
  stream.dispatchEvent(new MessageEvent("status", { data: JSON.stringify(snapshot) }));
}

// Measure work, not wall time. No matter how many sessions are on the page,
// a heartbeat should never construct a replacement list or river.
export async function checkHeartbeats() {
  const create = document.createElement, svg = document.createElementNS;
  let built = 0;
  try {
    document.createElement = function (...args) { built++; return create.apply(this, args); };
    document.createElementNS = function (...args) { built++; return svg.apply(this, args); };
    for (let i = 0; i < 3; i++) stream.dispatchEvent(new MessageEvent("ping"));
    await drawn();
  } finally {
    document.createElement = create;
    document.createElementNS = svg;
  }
  return built ? [`Heartbeats created ${built} elements`] : [];
}
