// All events, over the page.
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

export const wide = [
  ["Show problems", () => feed("problems"), () => text($("happened")).includes("failed") && !text($("happened")).includes("Send mail")],
  ["All events", () => feed("all"), () => text($("happened")).includes("test started")],
  ["Back to activity", () => feed(""), () => Boolean($("happened").querySelector("[data-show='run 4']"))],
  ...landing,
  ["a landing run among the events", "#happened [data-show='run 4']", () => text($("list")).includes("its worker went quiet") && text($("happened")).includes("test started")],
  ["the worker that it lost", "#list [data-show='worker worker-7f9c']", () => text($("list")).includes("Worker 7f9c")],
  ["back to the run", () => history.back(), () => text($("list")).includes("Started again")],
  ["Close", "#close", () => Boolean($("happened").querySelector("[data-show='run 4']"))],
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
