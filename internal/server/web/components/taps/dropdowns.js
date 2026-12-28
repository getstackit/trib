// The list of a dropdown, which opens above the page.
import { $, text } from "./tools.js";

const open = () => $("choices").matches(":popover-open");
const inside = box => box.left >= 0 && box.right <= innerWidth && box.bottom <= innerHeight;
const key = name => () => (open() ? document.activeElement : $("by")).dispatchEvent(new KeyboardEvent("keydown", { key: name, bubbles: true, cancelable: true }));

export const wide = [
  ["History under a dropdown", "#sections [data-show=main]", () => !$("river").hidden],
  ["open the list", "#by", open],
  ["Escape closes only the list", key("Escape"), () => !open() && !$("river").hidden && document.activeElement === $("by")],
  ["Close History", "#close", () => $("river").hidden],
];

export const everywhere = [
  ["Not grouped", "#by", () => open() && inside($("choices").getBoundingClientRect()) && text($("choices").querySelector("[aria-selected=true]")) === "Nothing"],
  ["Person", "#choices [value=author]", () => !open() && $("by").value === "author" && Boolean($("heads").children.length)],
  ["the arrow key on a dropdown", key("ArrowDown"), () => open() && document.activeElement.value === "author"],
  ["the arrow key in its list", key("ArrowUp"), () => document.activeElement.value === ""],
  ["Nothing", "#choices [value='']", () => !open() && $("by").value === ""],
];
