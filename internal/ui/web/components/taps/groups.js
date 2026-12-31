// The river and the list by session.
import { $, sessions, sheet } from "./tools.js";

const key = [
  ["River key in grouped work", "#key", () => $("symbols").matches(":popover-open") && $("symbols").querySelector(".pip .ring")],
  ["Hide the key", "#key", () => !$("symbols").matches(":popover-open")],
];

export const phone = [
  ["Group by session", sessions, () => !sheet() && $("heads").children.length > 2 && $("lane-names").children.length === $("heads").children.length],
  ...key,
  ["a lane", "#heads .lane", () => sheet() && Boolean($("list").querySelector(".group-of[open]"))],
  ["Close", "#close", () => !sheet()],
  ["the name of another lane", "#lane-names :nth-child(2)", () => sheet() && $("list").querySelectorAll(".group-of[open]").length === 1],
  ["Close", "#close", () => !sheet()],
];

export const wide = [
  ["Group by session", sessions, () => $("list").querySelectorAll(".group-of").length > 1 && $("heads").children.length > 2],
  ...key,
  ["one session", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open] .piece")) && Boolean($("dots").querySelector(".dim"))],
  ["another one’s lane", "#heads .lane:nth-child(2)", () => $("list").querySelectorAll(".group-of[open]").length === 1 && $("heads").children[1].getAttribute("aria-pressed") === "true"],
  ["the same lane again", "#heads .lane:nth-child(2)", () => !$("list").querySelector(".group-of[open]") && !$("dots").querySelector(".dim")],
];
