import { $, text } from "./tools.js";

const press = (key, options) => () => document.activeElement.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...options }));
const focused = selector => () => document.activeElement.matches(selector);
const guide = () => document.querySelector("dialog.shortcuts[open]");

export const everywhere = [
  ["Jump to the river", press("r"), focused("#bands .band:first-child")],
  ["Next river row", press("j"), focused("#bands .band:nth-child(2)")],
  ["Previous river row", press("k"), focused("#bands .band:first-child")],
  ["Shortcut guide", press("?", { shiftKey: true }), () => text(guide()).includes("History") && !text(guide()).includes("Depot")],
  ["Keep navigation in the guide", press("h"), () => guide() && $("river").hidden],
  ["Return from the guide", press("?"), focused("#bands .band:first-child")],
  ["Pick a change", press("ArrowRight"), () => !$("tip").hidden],
  ["Open that change", press("Enter"), focused("#list .piece[open] > summary")],
  ...matchMedia("(min-width: 900px)").matches ? [
    ["Pick another change in the same row", () => {
      document.querySelector("#bands .band").focus();
      press("ArrowRight")();
      press("ArrowRight")();
    }, () => !$("tip").hidden],
    ["Focus the new change with both open", press("Enter"), () => document.querySelectorAll("#list .piece[open]").length === 2 && text(document.activeElement.querySelector(".title")) === text($("tip").firstElementChild)],
  ] : [],
  ["Return to its river row", press("Escape"), focused("#bands .band:first-child")],
  ["Leave browser keys alone", press("h", { ctrlKey: true }), () => $("river").hidden],
  ["Jump to history", press("h"), () => location.pathname === "/history" && !$("river").hidden],
  ["Move to a commit", press("j"), focused("#rows .head > .title")],
  ["Jump to events", press("e"), focused("#happened .line")],
  ["Leave events", press("e"), () => !$("events").contains(document.activeElement)],
  ["Search by keyboard", press("/"), focused("#find")],
  ["Keep typing in the search", press("w"), focused("#find")],
  ["Ignore composing keys", press("Escape", { isComposing: true }), focused("#find")],
  ["Finish searching", press("Escape"), () => document.activeElement !== $("find")],
  ["Back to the river", press("r"), focused("#bands .band:first-child")],
];
