import { stackOf } from "../render.js";
import { tipOf } from "../stream.js";

const $ = id => document.getElementById(id);

export function riverControls(layout, mobile, show, focusDetails) {
  let cursor = "";

  // under returns the dot that a mouse is on.
  function under(e) {
    if (!layout() || e.pointerType !== "mouse") return null;
    const box = $("flow").getBoundingClientRect(), x = e.clientX - box.left, y = e.clientY - box.top;
    return layout().dots.find(d => Math.hypot(d.x - x, d.y - y) < 9);
  }

  // A branch can appear in several lists. Pointing at it in either view finds it in the other.
  let pointed;
  function point(dot) {
    if (dot === pointed) return;
    pointed = dot;
    for (const n of $("work").querySelectorAll(".pointed")) n.classList.remove("pointed");
    if (!dot) return;
    dot.node.classList.add("pointed");
    const related = stackOf(dot.piece);
    for (const t of layout().ties) if (related(t.a)) t.node.classList.add("pointed");
    for (const row of $("work").querySelectorAll("[data-work]")) {
      if (row.dataset.work === dot.piece.name) row.classList.add("pointed");
    }
  }

  function pointFromList() {
    const row = $("work").querySelector("[data-work]:hover") ?? $("work").querySelector("[data-work]:focus-visible");
    $("tip").hidden = true;
    point(row ? layout().dots.find(d => d.name === row.dataset.work) : undefined);
  }
  for (const type of ["pointerover", "pointerout", "focusin", "focusout"]) {
    $("work").addEventListener(type, e => {
      if (e.target.closest("[data-work]") && e.pointerType !== "touch") pointFromList();
    });
  }

  function tip(dot) {
    const tip = $("tip");
    tip.hidden = !dot;
    point(dot);
    if (!dot) { cursor = ""; return; }
    tip.replaceChildren(...tipOf(dot, layout()));
    tip.style.left = `${Math.max(0, Math.min(dot.x + 10, $("flow").clientWidth - tip.offsetWidth))}px`;
    tip.style.top = `${dot.y + 12}px`;
  }
  $("flow").addEventListener("pointermove", e => { cursor = ""; tip(under(e)); });
  $("flow").addEventListener("pointerleave", () => { if (!cursor) tip(); });
  // A lane leads to its group in the list. Picking the same again lets go of it.
  for (const place of [$("heads"), $("lane-names")]) place.addEventListener("click", e => {
    const head = e.target.closest("[data-lane]"), key = head?.dataset.lane;
    if (!head) return;
    show(mobile.matches ? "groups" : "events", null, { lane: key });
    [...$("list").querySelectorAll("details")].find(d => d.dataset.key === key)?.scrollIntoView({ block: "nearest" });
  });
  $("bands").addEventListener("focusout", () => tip());
  $("bands").addEventListener("keydown", e => {
    if (e.defaultPrevented || e.isComposing || e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return;
    const key = e.target.dataset.show;
    const dots = layout().dots.filter(d => d.band === key && d.name === d.piece.name);
    if (!dots.length) return;
    if (cursor && ["Enter", " "].includes(e.key)) {
      e.preventDefault();
      const name = cursor;
      tip();
      show(key, name);
      focusDetails(name);
    } else if (["ArrowLeft", "ArrowRight"].includes(e.key)) {
      e.preventDefault();
      const i = dots.findIndex(d => d.piece.name === cursor);
      const dot = e.key === "ArrowLeft" ? dots.at(i <= 0 ? -1 : i - 1) : dots[(i + 1) % dots.length];
      cursor = dot.piece.name;
      tip(dot);
    }
  });
  // Replacing bands can briefly move keyboard focus. Clear highlights
  // before comparing rows, then find the same dot in the new layout.
  function beforeDraw() {
    const at = cursor, hovered = !$("tip").hidden && $("flow").matches(":hover") && pointed?.name;
    point();
    return () => {
      cursor = at;
      if (cursor) tip(layout().dots.find(d => d.piece.name === cursor && d.band === document.activeElement.dataset.show));
      else if (hovered) tip(layout().dots.find(d => d.name === hovered));
      else pointFromList();
    };
  }

  return { beforeDraw, under, tip, hasCursor: () => Boolean(cursor) };
}
