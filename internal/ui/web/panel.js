// The panel with the events, at the right edge of a wide window. It opens by itself beside what
// somebody picked or searches for, with what happened to that, and goes when they let go of it.
// Whoever opens it by hand keeps it, and whoever hides it beside something isn't shown it again
// until they ask. On a phone the events are a sheet at the bottom instead, see page.js.

// roomy says whether there is room for it beside the lists. In a narrower window it is above
// them, so there it only opens by hand.
const roomy = matchMedia("(min-width: 80rem)");
// Covering the work is temporary, even for someone who pins the wide panel.
let covering = false;
export const overlay = () => covering;
const store = "events panel";
let choice = localStorage.getItem(store) ?? ""; // "open", "shut", or nothing for by itself

const byItself = picked => picked && roomy.matches;

export const isOpen = picked => !roomy.matches ? covering : choice === "open" || choice !== "shut" && byItself(picked);

export function toggle(picked) {
  if (!roomy.matches) { covering = !covering; return; }
  const next = !isOpen(picked);
  choice = next === byItself(picked) ? "" : next ? "open" : "shut";
  if (choice) localStorage.setItem(store, choice);
  else localStorage.removeItem(store);
}

export const resized = act => roomy.addEventListener("change", () => { covering = false; act(); });
