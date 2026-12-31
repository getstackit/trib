// Searching, which stays beside its field on a phone.
import { $, search, sheet , text } from "./tools.js";

// In a compact header search replaces the other controls, including in keyboard order.
export const everywhere = matchMedia("(max-width: 1399px)").matches ? [
  ["open search", "#begin-search", () => document.activeElement === $("find") && !$("me").offsetWidth],
  ["count search results", () => search("cart"), () => $("result-count").textContent === $("list").querySelector("h2")?.textContent && $("end-search").offsetWidth],
  ["return to search", () => $("find").dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })), () => document.activeElement === $("begin-search") && !$("find").value && $("me").offsetWidth],
] : [];

export const wide = [
  ["begin a search", () => search("ca"), () => $("find").value === "ca"],
  ["finish the search", () => search("cart"), () => new URL(location).searchParams.get("find") === "cart" && $("pane").getBoundingClientRect().top < innerHeight / 2],
  ["Back clears the whole search", () => history.back(), () => !$("find").value && !new URL(location).searchParams.has("find")],
];

export const phone = [
  ["search above the river", () => search("cart"), () => !sheet() && $("list").querySelector(".piece") && $("find").offsetTop < $("pane").offsetTop && $("pane").offsetTop < $("flow").offsetTop],
  ["compact events keep run links for the expanded list", () => {}, () => {
    const links = $("happened").querySelector(".links");
    return links && !links.offsetHeight && $("happened").offsetHeight <= $("events").offsetHeight;
  }],
  ["clear search", () => search(""), () => text($("list")).startsWith("Needs you")],
];
