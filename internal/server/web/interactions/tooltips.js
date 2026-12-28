import { dialsOf } from "../dials.js";
import { put } from "../parts.js";
import { explain } from "../parts/dials.js";
import { explain as explainPlace } from "../workers.js";

const $ = id => document.getElementById(id);

export const placeAt = e => e.target.closest("[data-tip]")?.dataset.tip ?? "";

export function tooltips(status) {
  // Dials and the squares of workers explain themselves to whoever points at one. So do dials to
  // whoever gets there by keyboard. A finger opens them.
  let explaining = "";
  function explained(key = explaining) {
    const data = status();
    const tip = $("explain"), d = key && dialsOf(data).find(o => `dial ${o.key}` === key);
    const node = d ? $("dials").querySelector(`[data-key="${key}"]`) : key && [...$("bands").querySelectorAll("[data-tip]")].find(n => n.dataset.tip === key);
    const says = !node ? null : d ? explain(d) : explainPlace(data, key);
    explaining = says ? key : "";
    tip.hidden = !says;
    if (!says) return;
    put(tip, says);
    // Beside the squares, so that the others stay in sight.
    const beside = d ? null : node.parentElement.getBoundingClientRect();
    const box = node.getBoundingClientRect(), end = $("dials").getBoundingClientRect().right;
    tip.style.left = `${scrollX + Math.max(16, Math.min(beside ? beside.right + 12 : box.left, end - tip.offsetWidth))}px`;
    tip.style.top = `${scrollY + Math.min(beside ? box.top - 8 : box.bottom + 8, innerHeight - tip.offsetHeight - 8)}px`;
  }
  $("bands").addEventListener("pointerover", e => { if (e.pointerType === "mouse") explained(placeAt(e)); });
  $("bands").addEventListener("pointerleave", () => explained(""));
  const dialAt = e => e.target.closest(".dial")?.dataset.key ?? "";
  $("dials").addEventListener("pointerover", e => { if (e.pointerType === "mouse") explained(dialAt(e)); });
  $("dials").addEventListener("pointerleave", () => explained(""));
  $("dials").addEventListener("focusin", e => { if (e.target.matches(":focus-visible")) explained(dialAt(e)); });
  $("dials").addEventListener("focusout", () => explained(""));
  addEventListener("keydown", e => { if (e.key === "Escape") explained(""); });

  return explained;
}
