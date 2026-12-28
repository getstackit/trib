// @ts-check
// A view keeps one answer. Its key says when to ask again, its scope says
// whether the previous answer is useful while the next one is on the way.
// Only reads may retry. A later draw retries a failed read while still open.
/** @param {string} description */
export function resource(description, request = fetch, now = Date.now) {
  let pending, asked, scope, retryAt;
  const state = { value: null, problem: "", loading: false, load, stop };

  function stop() {
    if (!pending) return;
    pending.abort();
    pending = asked = undefined;
    state.loading = false;
  }

  async function load(key, url, changed, forWhom = "") {
    if (asked === key && (pending || !state.problem || now() < retryAt)) return;
    stop();
    if (forWhom !== scope) state.value = null;
    scope = forWhom;
    asked = key;
    state.loading = true;
    state.problem = "";
    pending = new AbortController();
    const { signal } = pending;
    try {
      const reply = await request(url, { signal: AbortSignal.any([signal, AbortSignal.timeout(60_000)]) });
      if (!reply.ok) throw new Error((await reply.text()).trim() || String(reply.status));
      const value = await reply.json();
      if (signal.aborted) return;
      state.value = value;
    } catch (err) {
      if (signal.aborted) return;
      state.problem = description + err.message;
      retryAt = now() + 15_000;
    }
    pending = undefined;
    state.loading = false;
    changed();
  }
  return state;
}
