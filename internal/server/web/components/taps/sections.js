// The links at the top of the page. On a phone each covers the page until it is closed.
import { $, sheet, text } from "./tools.js";

const link = name => `header [data-key="section ${name}"]`, current = () => text(document.querySelector("header nav [aria-current]"));
const phone = () => matchMedia("(max-width: 899px)").matches;

export const more = phone() ? [
  ["More sections", "#more-button", () => $("more-sections").matches(":popover-open") && $("sections").scrollWidth <= $("sections").clientWidth],
] : [];

function opens(name, path, words) {
  const secondary = phone() && name !== "Environments";
  return [
    ...(secondary ? more : []),
    [name, link(name), () => (!phone() || text($("sheet-title")).startsWith(name)) && (phone() || $("pane").offsetTop <= $("flow").offsetTop + 16) && current() === name && location.pathname === path && text($("list")).includes(words) && sheet() === phone()],
    [`Close ${name}`, "#close", () => current() === "River" && !sheet() && (!secondary || document.activeElement === $("more-button"))],
  ];
}

export const everywhere = [
  ["History", link("History"), () => current() === "History" && location.pathname === "/history" && !$("river").hidden],
  ["Close History", "#close", () => current() === "River" && $("river").hidden],
  ...opens("Speed", "/dials/wait", "Every landing"),
  ...opens("Workers", "/workers", "Waiting for a worker"),
  ...opens("Tests", "/tests", "Fail at random"),
  ...opens("Environments", "/environments", "production"),
];

export const wide = [
  ["River key", () => $("key").click(), () => $("symbols").matches(":popover-open")],
  ["Hide the key", () => $("key").click(), () => !$("symbols").matches(":popover-open")],
  ["Workers beside the river", link("Workers"), () => current() === "Workers"],
  ["Return to what needs attention", "#overview [data-show=events]", () => current() === "River" && Boolean($("asks").children.length)],
  ["Workers again", link("Workers"), () => current() === "Workers"],
  ["River", link("River"), () => current() === "River" && !text($("list")).includes("Waiting for a worker")],
];
