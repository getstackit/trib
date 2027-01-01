// All channels.
import { shaOf, short } from "../samples.js";
import { $, sheet, text } from "./tools.js";

export const everywhere = [
  ["Releases", "#sections [data-show=environments]", () => $("list").querySelectorAll(".environment").length === 2 && $("river").hidden],
  ["Requirements", "#list .environment:last-child summary", () => text($("list").querySelector(".environment details[open]")).includes("soak")],
  ["Roll back", "#list .environment [data-show='rollback production']", () => text($("list")).includes("Roll back production") && location.pathname === "/rollback/production"],
  ["Back to releases", () => history.back(), () => Boolean($("list").querySelector(".environment details[open]"))],
  ["Release history", "#list .environment [data-show='releases production']", () => text($("list")).includes("production history")],
  ["Back to requirements", () => history.back(), () => Boolean($("list").querySelector(".environment details[open]"))],
  ["Close releases", "#close", () => !sheet() && !$("list").querySelector(".environment")],
];

export const candidate = [
  ["Review candidate", "#list .environment [data-promote=production][data-commit^='" + short(2) + "']", () => location.pathname === `/promote/production/${shaOf(2).slice(0, 12)}` && text($("list")).includes("to production") && document.activeElement.dataset.key === "release-title"],
  ["Missing evidence", "#list .review-notes summary", () => text($("list").querySelector(".review-notes[open]")).includes("opens")],
  ["Check destination", "#list [data-do=sure]", () => document.activeElement.dataset.key === "confirm" && text(document.activeElement).includes(`production will run ${short(2)} instead of ${short(5)}`)
    && document.activeElement.nextElementSibling.dataset.do === "no" && text($("list").querySelector("[data-do=yes]")) === `Promote ${short(2)} to production`],
  ["Cancel", "#list [data-do=no]", () => document.activeElement.dataset.do === "sure"],
  ["Back to all four", () => history.back(), () => $("list").querySelectorAll(".environment").length === 4],
  ["Close to get to Speed", "#close", () => !$("list").querySelector(".environment")],
  ["Speed", "#sections [data-key='section Speed']", () => $("dials").querySelectorAll(".dial").length === 5],
  ["Newest version", ".dial[data-show='dial ready']", () => $("list").querySelector(".go")?.dataset.promote === "production" && $("list").querySelectorAll(".go").length === 2],
  ["Review that same release", "#list .go[data-promote=production]", () => location.pathname === `/promote/production/${shaOf(2).slice(0, 12)}` && !$("list").querySelector("[data-do=yes]") && Boolean($("list").querySelector("[data-do=sure]"))],
  ["All channels from review", "#parent", () => $("list").querySelectorAll(".environment").length === 4],
  ["Release history", "#list [data-show='releases production']", () => text($("list")).includes("production history")],
  ["All channels from history", "#parent", () => location.pathname === "/releases" && !$("parent").offsetHeight],
];
