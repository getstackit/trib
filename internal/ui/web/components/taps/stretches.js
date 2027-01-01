// The stretches of the river, and the work in one.
import { $, sheet } from "./tools.js";

export const phone = [
  ["a stretch of the river", ".band", () => sheet() && Boolean($("list").querySelector(".piece"))],
  ["Close", "#close", () => !sheet()],
];

export const wide = [
  ["a stretch of the river", ".band", () => Boolean($("list").querySelector(".piece"))],
  ["the same stretch again", ".band", () => $("work").classList.contains("picked") && Boolean($("list").querySelector(".piece"))],
  ["a work row highlights its dot", () => document.querySelector("#list .piece > summary").focus(), () => Boolean($("dots").querySelector(".pip.pointed"))],
  ["a dot highlights its row", tick => {
    const band = document.querySelector(".band");
    band.focus();
    band.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
    // Force the same replacement as a clock tick that changes the elapsed time.
    band.dataset.expired = "true";
    tick();
  }, () => document.querySelector("#list .pointed .title")?.textContent === $("tip").firstElementChild?.textContent && !$("tip").hidden],
  ["work in that list", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open]"))],
  ["back", () => history.back(), () => !$("list").querySelector(".piece[open]")],
];
