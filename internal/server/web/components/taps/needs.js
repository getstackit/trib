// The inbox, with what needs people.
import { $, sheet, text } from "./tools.js";

const number = () => text($("inbox").querySelector(".count")), fresh = () => $("list").querySelectorAll(".attention .new").length;

export const wide = [
  ["Inbox", "#inbox", () => location.pathname === "/needs" && $("inbox").getAttribute("aria-current") === "page" && fresh() === 2 && number() === "2" && text($("list").querySelector(".attention .by > :first-child")) === "Blocks 2 others" && text($("list")).includes("View conflict")],
  ["Inspect a returned change", "#list .attention button[data-show]", () => Boolean($("list").querySelector(".piece[open]"))],
  ["Back to the inbox, where that isn’t new any more", "#inbox", () => fresh() === 1 && number() === "2" && Boolean($("inbox").querySelector(".new"))],
  ["Close", "#close", () => !$("offers").hidden && Boolean($("offers").children.length)],
];

export const phone = [
  ["Inbox", "#inbox", () => sheet() && text($("sheet-title")) === "Inbox 2" && fresh() === 2],
  ["Mark all as read", "#list [data-do=read]", () => !fresh() && !$("inbox").querySelector(".new") && number() === "2" && !$("list").querySelector("[data-do=read]")],
  ["work in that list", "#list .attention button[data-show]", () => sheet() && Boolean($("list").querySelector(".piece[open]"))],
  ["back", () => history.back(), () => sheet() && Boolean($("list").querySelector(".attention"))],
  ["Close", "#close", () => !sheet() && document.activeElement === $("inbox")],
];
