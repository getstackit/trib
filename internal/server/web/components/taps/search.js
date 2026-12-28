// Searching, which stays beside its field on a phone.
import { $, search, sheet } from "./tools.js";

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
  ["clear search", () => search(""), () => $("pane").hidden],
];
