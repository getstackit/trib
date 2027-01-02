import { slower } from "./speed.js";

// The sample replies are local, but reading a body still takes time. A status
// reply can start more reads, for instance for events or for each project.
let reading = 0;
function track(body) {
  reading++;
  return body.finally(() => reading--);
}

export class Answer extends Response {
  json() { return track(super.json()); }
  text() { return track(super.text()); }
}

const frame = () => new Promise(requestAnimationFrame);

// Give the resize observers a turn to redraw at the final width before measuring.
export async function drawn() {
  let quiet = 0;
  while (quiet < 2) {
    await frame();
    quiet = reading ? 0 : quiet + 1;
  }
}

// A press may take another turn, for example when going back in the history. A slow machine
// gets longer, and browser_test.go hears how slow it is, as that can be why nothing happened.
export async function until(happened) {
  const start = performance.now();
  for (let patience = 2000; ;) {
    await frame();
    if (!reading && happened()) return true;
    const waited = performance.now() - start;
    if (waited < patience) continue;
    const times = slower();
    document.documentElement.dataset.slower = times;
    patience = 2000 * Math.min(times, 10);
    if (waited >= patience) return false;
  }
}
