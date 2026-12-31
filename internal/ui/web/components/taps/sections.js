// The links at the top of the page. On a phone each covers the page until it is closed.
import { $, sheet, text } from "./tools.js";

const link = name => `header [data-key="section ${name}"]`, current = () => text(document.querySelector("header nav [aria-current]")), home = () => !document.querySelector("header nav [aria-current]");
const phone = () => matchMedia("(max-width: 899px)").matches;

function opens(name, path, words) {
  return [
    [name, link(name), () => ($("dials").offsetHeight > 0) === (name === "Speed") && !$("dials").closest("[inert]") && (!phone() || text($("sheet-title")).startsWith(name)) && (phone() || $("pane").offsetTop <= $("flow").offsetTop + 16) && current() === name && location.pathname === path && text($("list")).includes(words) && sheet() === phone()],
    [`Close ${name}`, "#close", () => home() && !sheet()],
  ];
}

export const everywhere = [
  ["All sections fit", () => {}, () => $("sections").scrollWidth <= $("sections").clientWidth],
  ["River key", "#key", () => $("symbols").matches(":popover-open")],
  ["Hide the key", "#key", () => !$("symbols").matches(":popover-open")],
  ["History", link("History"), () => current() === "History" && location.pathname === "/history" && !$("river").hidden],
  ["Close History", "#close", () => home() && $("river").hidden],
  ...opens("Speed", "/dials/wait", "Every landing"),
  ...opens("Workers", "/workers", "Waiting for a worker"),
  ...opens("Tests", "/tests", "Fail at random"),
  ...opens("Releases", "/releases", "production"),
];

export const wide = [
  ["Workers beside the river", link("Workers"), () => current() === "Workers"],
  ["The logo leads to the river", "#front", () => home() && text($("list")).startsWith("Needs you")],
];
