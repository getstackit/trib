// All events, over the page.
import { workerName } from "../samples.js";
import { $, sheet, text } from "./tools.js";

function feed(value) {
  $("feed").value = value;
  $("feed").dispatchEvent(new Event("change"));
}

const request = "#happened [data-key='event request a']";
const opened = () => Boolean(document.querySelector(request + "[open] [data-show='run two']"));
const landing = [
  ["a landing with two runs", request + " > summary", opened],
  ["its last run", request + " [data-show='run two']", () => text($("list")).includes("Round totals")],
  ["back to its steps", () => history.back(), opened],
  ["fold the landing", request + " > summary", () => Boolean(document.querySelector(request + ":not([open])"))],
];

const panel = () => $("events").getClientRects().length > 0;
function fullWidth() {
  const gutter = parseFloat(getComputedStyle(document.body).paddingInlineStart);
  const edge = document.documentElement.clientWidth - gutter;
  return [document.querySelector("header"), $("work")].every(node => {
    const { left, right } = node.getBoundingClientRect();
    return Math.abs(left - gutter) < 1 && Math.abs(right - edge) < 1;
  });
}

const press = id => () => $(id).click();
export const overlay = [
  ["Events over work", "#panel", () => panel() && $("pane").inert && document.activeElement === $("raise")],
  ["Close returns to Events", "#raise", () => !panel() && !$("pane").inert && document.activeElement === $("panel")],
  ["Open Events again", "#panel", panel],
  ["Escape closes Events", () => $("feed").dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })), () => !panel() && !$("pane").inert],
  ["Open the panel", "#panel", panel],
  ["Open a run", "#happened [data-show='run 4']", () => !panel() && !$("pane").inert && text($("list")).includes("its worker went quiet")],
];

export const wide = [
  ["Work fills the page before opening Events", () => {}, () => !panel() && fullWidth()],
  // In a narrower window it covers the lists, so there it only opens by hand.
  ...matchMedia("(min-width: 80rem)").matches ? [
    ["a commit brings its events", "#log .commit .title", () => panel() && text($("about")).startsWith("about")],
    ["Closing Events restores the full width", "#panel", () => !panel() && fullWidth()],
    ["another commit doesn’t bring them back", "#log .commit:nth-of-type(n+3) .title", () => !panel()],
    ["ask for them again", "#panel", panel],
    ["letting go of it hides them", press("close"), () => !panel()],
  ] : [],
  ["Events", "#panel", () => panel() && $("panel").getAttribute("aria-expanded") === "true"],
  ["Show problems", () => feed("problems"), () => text($("happened")).includes("failed") && !text($("happened")).includes("Send mail")],
  ["All events", () => feed("all"), () => text($("happened")).includes("test started")],
  ["Back to activity", () => feed(""), () => Boolean($("happened").querySelector("[data-show='run 4']"))],
  ...landing,
  ["a landing run among the events", "#happened [data-show='run 4']", () => text($("list")).includes("its worker went quiet") && text($("happened")).includes("test started")],
  ["the worker that it lost", `#list [data-show='worker ${workerName(0)}']`, () => text($("list")).includes("Worker d6861")],
  ["back to the run", () => history.back(), () => text($("list")).includes("Started again")],
  ["Close", "#close", () => Boolean($("happened").querySelector("[data-show='run 4']"))],
  ["Hide events", "#panel", () => !panel()],
];

export const phone = [
  ["Events", "#raise", () => document.documentElement.classList.contains("raised")],
  ["Show less", "#raise", () => !document.documentElement.classList.contains("raised")],
  ["Events, once more", "#raise", () => document.documentElement.classList.contains("raised")],
  ...landing,
  ["a landing run among them", "#happened [data-show='run 4']", () => sheet() && text($("list")).includes("its worker went quiet")],
  ["Close", "#close", () => !sheet()],
  ["Show less, once more", "#raise", () => !document.documentElement.classList.contains("raised")],
];
