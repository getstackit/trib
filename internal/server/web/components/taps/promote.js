// Promoting, and what was released before.
import { $, sheet, text } from "./tools.js";

const drawn = () => $("code").open && Boolean($("code").querySelector(".file[open] diffs-container"));

export const phone = [
  ["the line about promoting", "#offers .line", () => sheet() && text($("list")).includes("to production")],
  ["All releases", "#list [data-show^=releases]", () => sheet() && text($("list")).includes("Releases to production")],
  ["one release", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code", "#list .piece[open] > [data-code]", drawn],
  ["Close", "#code .above .fold:last-child", () => !$("code").open && sheet()],
  ["Close", "#close", () => !sheet()],
];

export const wide = [
  ["Environments", "#sections [data-show=environments]", () => Boolean($("list").querySelector(".environment"))],
  ["Releases", "#list .environment [data-show='releases production']", () => text($("list")).includes("Releases to production")],
  ["one release", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code", "#list .piece[open] > [data-code]", drawn],
  ["one column or two", "#code .sides", () => text($("code").querySelector(".sides")) === "One column" && drawn()],
  ["back", () => history.back(), () => !$("code").open && Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code again", "#list .piece[open] > [data-code]", drawn],
  ["Close", "#code .above .fold:last-child", () => !$("code").open && !location.search.includes("code=")],
  ["Close", "#close", () => !text($("list")).includes("Releases to production")],
  ["Other versions", "#offers [data-promote]", () => text($("list")).includes("to production")],
  ["Close", "#close", () => !text($("list")).includes("to production")],
];
