import { icon } from "../../parts/icon.js";
import { el } from "../../words.js";
import { above, own } from "./tools.js";

const dropped = (label, names, chosen) => el("div", "pop options", el("b", "", label), ...names.map(name => {
  const row = el("button", "", el("span", "", name), name === chosen ? icon("passed") : null);
  row.setAttribute("aria-selected", name === chosen);
  return row;
}));

export default {
  name: "Dropdown",
  about: "A choice, which opens a list above the page. A finger gets the list of the phone.",
  code: "parts/pop.js dropdowns, parts/pop.css",
  examples: [
    ["Its list", () => above(dropped("Group work by", ["Nothing", "Person", "Session", "Folder"], "Person"))],
    ["Its list, from the keyboard", () => { const list = above(dropped("Group work by", ["Nothing", "Person", "Session", "Folder"], "Person")); list.classList.add("keys"); return list; }],
    ["In a form", () => { const node = own("#lanes .pick"); node.className = "pick field"; node.firstElementChild.id = "choice"; return node; }],
  ],
};
