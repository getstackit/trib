// What landed, from a stage at its side.
import { $, text } from "./tools.js";

export const wide = [
  ["a stage", "#log .label", () => !$("river").hidden],
  ["Close", "#close", () => $("river").hidden],
];

// Only where a commit has more checks than are named at first.
export const proven = [
  ["what the commit says", () => {}, () => text($("rows").querySelector(".picked .message")).includes("People asked")],
  ["its checks", "#rows [data-fold='checks fast']", () => text($("rows").querySelector(".picked")).includes("static-analysis")],
  ["fewer of them", "#rows [data-fold='checks fast']", () => !text($("rows").querySelector(".picked")).includes("static-analysis")],
  ["a stage beside them", "#rows .stages [data-show='stage fast']", () => location.pathname === "/stages/fast" && text($("rows").querySelector(".picked")).includes("static-analysis")],
  ["the same stage closes it", "#rows .stages [data-show='stage fast']", () => !$("rows").querySelector(".picked")],
];

// Only where more stages are at one commit than fit beside it.
export const crowded = [
  ["the labels without room", "#log .rest", () => text($("log")).includes("canary") && text($("log").querySelector(".rest")) === "fewer"],
  ["one of them", "#log [data-show='stage qa']", () => !$("river").hidden && text($("log")).includes("canary")],
  ["Close", "#close", () => $("river").hidden],
  ["fewer", "#log .rest", () => !text($("log")).includes("canary") && text($("log").querySelector(".rest")).startsWith("+")],
];
