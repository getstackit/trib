// All events, over the page.
import { $, sheet, text } from "./tools.js";

export const wide = [
  ["a landing run among the events", "#happened [data-show='run 4']", () => text($("list")).includes("its worker went quiet") && text($("happened")).includes("test started")],
  ["the worker that it lost", "#list [data-show='worker worker-7f9c']", () => text($("list")).includes("Worker 7f9c")],
  ["back to the run", () => history.back(), () => text($("list")).includes("Started again")],
  ["Close", "#close", () => Boolean($("happened").querySelector("[data-show='run 4']"))],
];

export const phone = [
  ["All events", "#raise", () => document.documentElement.classList.contains("raised")],
  ["Show less", "#raise", () => !document.documentElement.classList.contains("raised")],
  ["All events, once more", "#raise", () => document.documentElement.classList.contains("raised")],
  ["a landing run among them", "#happened [data-show='run 4']", () => sheet() && text($("list")).includes("its worker went quiet")],
  ["Close", "#close", () => !sheet()],
  ["Show less, once more", "#raise", () => !document.documentElement.classList.contains("raised")],
];
