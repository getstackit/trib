// The environments side by side.
import { $, sheet, text } from "./tools.js";

export const everywhere = [
  ["Environments", "#sections [data-show=environments]", () => $("list").querySelectorAll(".environment").length === 2 && $("river").hidden],
  ["Requirements", "#list .environment:last-child summary", () => text($("list").querySelector(".environment details[open]")).includes("soak")],
  ["Roll back", "#list .environment [data-show='rollback production']", () => text($("list")).includes("Roll back production") && location.pathname === "/rollback/production"],
  ["Back to environments", () => history.back(), () => Boolean($("list").querySelector(".environment details[open]"))],
  ["Release history", "#list .environment [data-show='releases production']", () => text($("list")).includes("Releases to production")],
  ["Back to requirements", () => history.back(), () => Boolean($("list").querySelector(".environment details[open]"))],
  ["Close environments", "#close", () => !sheet() && !$("list").querySelector(".environment")],
];

export const candidate = [
  ["Review candidate", "#list .environment [data-promote=production][data-commit^='0003']", () => location.pathname === `/promote/production/${"0003".repeat(3)}` && text($("list")).includes("to production") && document.activeElement.dataset.key === "release-title"],
  ["Missing evidence", "#list .review-notes summary", () => text($("list").querySelector(".review-notes[open]")).includes("opens")],
  ["Check destination", "#list [data-do=sure]", () => document.activeElement.dataset.key === "confirm" && text(document.activeElement).includes("production will run 00030003 instead of 00060006")
    && document.activeElement.nextElementSibling.dataset.do === "no" && text($("list").querySelector("[data-do=yes]")) === "Promote 00030003 to production"],
  ["Cancel", "#list [data-do=no]", () => document.activeElement.dataset.do === "sure"],
  ["Back to all four", () => history.back(), () => $("list").querySelectorAll(".environment").length === 4],
  ["Newest version", ".dial[data-show='dial ready']", () => $("list").querySelector(".go")?.dataset.promote === "production" && $("list").querySelectorAll(".go").length === 2],
  ["Review that same release", "#list .go[data-promote=production]", () => location.pathname === `/promote/production/${"0003".repeat(3)}` && $("dials").offsetHeight > 0 && !$("list").querySelector("[data-do=yes]") && Boolean($("list").querySelector("[data-do=sure]"))],
  ["All environments from review", "#parent", () => $("list").querySelectorAll(".environment").length === 4],
  ["Release history", "#list [data-show='releases production']", () => text($("list")).includes("Releases to production")],
  ["All environments from history", "#parent", () => location.pathname === "/environments" && !$("parent").offsetHeight],
];
