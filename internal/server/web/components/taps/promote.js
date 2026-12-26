// Promoting, and what was released before.
import { $, sheet, text } from "./tools.js";

export const phone = [
  ["the line about promoting", "#offers .line", () => sheet() && text($("list")).includes("to production")],
  ["All releases", "#list [data-show^=releases]", () => sheet() && text($("list")).includes("Releases to production")],
  ["Close", "#close", () => !sheet()],
];

export const wide = [
  ["Environments", "#sections [data-show=environments]", () => Boolean($("list").querySelector(".environment"))],
  ["Releases", "#list .environment [data-show='releases production']", () => text($("list")).includes("Releases to production")],
  ["one release", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open] .change"))],
  ["its diff", "#list .piece[open] > [data-release]", () => Boolean($("list").querySelector(".diff"))],
  ["Close", "#close", () => !text($("list")).includes("Releases to production")],
  ["Other versions", "#offers [data-promote]", () => text($("list")).includes("to production")],
  ["Close", "#close", () => !text($("list")).includes("to production")],
];
