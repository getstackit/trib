// Gets what the commit says that somebody picked, from message.json. A commit never changes, so
// each is only asked for once.
import { below } from "./address.js";

const known = new Map();
let asked = "";

// messageOf is what is known of that by now, or a problem with it.
export const messageOf = sha => known.get(sha);

export async function follow(sha, changed) {
  if (sha === asked) return;
  asked = sha;
  if (!sha || Array.isArray(known.get(sha))) return;
  try {
    const reply = await fetch(below(`message.json?${new URLSearchParams({ of: sha })}`), { signal: AbortSignal.timeout(60_000) });
    if (!reply.ok) throw new Error((await reply.text()).trim() || reply.status);
    known.set(sha, await reply.json());
  } catch (err) {
    known.set(sha, { problem: `Can’t get its message: ${err.message}` });
  }
  changed();
}
