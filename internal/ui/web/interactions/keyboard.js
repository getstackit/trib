import * as panel from "../panel.js";
import { view } from "../view.js";
import { move, shortcuts } from "./shortcuts.js";

const $ = id => document.getElementById(id);
const sections = () => [...document.querySelectorAll("#front, #sections a")];
const flow = "#bands button, #log .commit > button.title";
const details = "#list summary, #list button[data-show], #list .line > a.go, #river:not([hidden]) .head > button.title";
const events = "#happened summary, #happened button.line";

function guide() {
  return [
    ["/", "Find work and events"],
    ...sections().map(a => [a.ariaKeyShortcuts, a.ariaLabel || a.textContent]),
    ["e", "Events"],
    ["j ↓", "Next row"], ["k ↑", "Previous row"],
    ["← →", "Pick a change in a river row"],
  ];
}

// Tab from the river would skip the details, which precede it on the page.
export function focusDetails(name) {
  const picked = name ? $("list").querySelector(`summary[data-work="${CSS.escape(name)}"]`)
    : document.querySelector("#river:not([hidden]) .picked .head > button.title");
  const row = picked ?? [...document.querySelectorAll(details)].find(n => n.checkVisibility() && !n.disabled);
  (row ?? $("close")).focus();
}

export function keyboard({ mobile, show, river, togglePanel }) {
  function visitEvents() {
    const inside = $("events").contains(document.activeElement);
    const sheet = $("pane").classList.contains("sheet");
    // In a sheet the events are part of the list, with no separate toggle.
    const toggle = $(mobile.matches ? "raise" : "panel");
    const open = mobile.matches ? view.open.has("events") : !$("events").hidden;
    if (inside) {
      if (!sheet && open) toggle.click();
      (sheet ? $("close") : toggle).focus();
    } else {
      if (!sheet && !open) toggle.click();
      (document.querySelector(events) ?? $("feed")).focus();
    }
  }

  shortcuts(guide, e => {
    if (view.code) return;
    if (["j", "k", "ArrowUp", "ArrowDown"].includes(e.key)) {
      const inFlow = e.target.closest("#flow") || !e.target.closest("#pane") && view.show === "events" && !view.find;
      move(e, e.target.closest("#events") ? events : inFlow ? flow : details);
      return;
    }
    if ((e.key === "e" || e.key === "Escape" && e.target.closest("#events")) && !$("work").hidden) {
      e.preventDefault();
      if (!e.repeat) visitEvents();
      return;
    }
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
      else if (view.show !== "events") {
        const from = document.querySelector("#bands [aria-pressed=true], #log .chosen > .title") ?? document.querySelector("#sections [aria-current]");
        show("events");
        if (from?.dataset.key) document.querySelector(`[data-key="${CSS.escape(from.dataset.key)}"]`)?.focus();
      } else if ($("list").querySelector(".piece[open]")) {
        for (const d of $("list").querySelectorAll(".piece[open]")) d.open = false;
      } else if (mobile.matches && view.open.has("events")) $("raise").click();
      else if (!mobile.matches && !$("events").hidden) togglePanel();
      else return;
      e.preventDefault();
    } else if (e.key === "/") {
      e.preventDefault();
      if ($("pane").classList.contains("sheet")) show("events");
      if ($("begin-search").offsetWidth) $("begin-search").click();
      $("find").focus();
      $("find").select();
    } else {
      const link = sections().find(a => a.ariaKeyShortcuts === e.key);
      if (!link || e.repeat) return;
      e.preventDefault();
      link.click();
      if (link === $("front")) (document.querySelector(flow) ?? link).focus();
      else $("close").focus({ preventScroll: true });
    }
  });
}
