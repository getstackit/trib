// What needs people, which is a list of its own on a phone.
import { $, sheet, text } from "./tools.js";

export const wide = [
  ["Actions for both tasks", () => {}, () => $("asks").querySelectorAll(".attention .go").length === 2 && text($("asks")).includes("Blocks 2 others")],
  ["Inspect a returned change", "#asks .attention button[data-show]", () => Boolean($("list").querySelector(".piece[open]"))],
  ["Back to the river", "#close", () => !$("asks").hidden && Boolean($("asks").children.length)],
];

export const phone = [
  ["both tasks are visible", () => {}, () => $("asks").querySelectorAll(".line").length === 2],
  ["what needs people", "#asks [data-show=needs]", () => sheet() && text($("list")).includes("Needs attention") && Boolean($("list").querySelector(".attention .go"))],
  ["work in that list", "#list .attention button[data-show]", () => sheet() && Boolean($("list").querySelector(".piece[open]"))],
  ["back", () => history.back(), () => sheet() && text($("list")).includes("Needs attention")],
  ["Close", "#close", () => !sheet() && document.activeElement.dataset.key === "needs"],
];
