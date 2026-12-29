import * as panel from "../panel.js";
import { view } from "../view.js";

const $ = id => document.getElementById(id);

export function keyboard({ mobile, show, river, togglePanel }) {
  document.addEventListener("keydown", e => {
    if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.key !== "Escape" && e.target.matches("select, textarea")) return;
    if (view.code || document.querySelector(":popover-open")) return;
    if (panel.overlay()) {
      if (e.key === "Escape") { e.preventDefault(); togglePanel(); }
      return;
    }
    if (e.key === "Escape") {
      if (view.find || $("end-search").offsetWidth) {
        e.preventDefault();
        if ($("end-search").offsetWidth) $("end-search").click();
        else { show("events"); $("find").focus(); }
        return;
      }
      if (e.target === $("find")) e.target.blur();
      if (river.hasCursor()) river.tip();
      else if (view.show !== "events") show("events");
      else if ($("list").querySelector(".piece[open]")) {
        for (const d of $("list").querySelectorAll(".piece[open]")) d.open = false;
      } else if (mobile.matches && view.open.has("events")) $("raise").click();
      else if (!mobile.matches && !$("events").hidden) togglePanel();
      else return;
      e.preventDefault();
    } else if (e.key === "/" && !e.target.matches("input")) {
      e.preventDefault();
      if ($("pane").classList.contains("sheet")) show("events");
      if ($("begin-search").offsetWidth) $("begin-search").click();
      $("find").focus();
      $("find").select();
    } else if (["ArrowUp", "ArrowDown"].includes(e.key) && e.target.matches(".piece > summary, .band")) {
      const items = [...document.querySelectorAll(e.target.matches(".band") ? ".band" : ".piece > summary")].filter(n => n.getClientRects().length);
      const next = items[items.indexOf(e.target) + (e.key === "ArrowUp" ? -1 : 1)];
      if (next) { e.preventDefault(); next.focus(); }
    }
  });
}
