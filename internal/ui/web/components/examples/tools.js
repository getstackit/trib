// What the examples use to draw a part of the page by itself.
import { groupsFor, lanesOf } from "../../groups.js";
import { searchField } from "../../interactions/search.js";
import { logOf } from "../../log.js";
import { headline as drawHeadline } from "../../parts/headline.js";
import { headline } from "../../rows.js";
import { drawStream, riverKey, tipOf } from "../../stream.js";
import { view } from "../../view.js";
import { el } from "../../words.js";
import { piecesOf, upperOf } from "../../work.js";
import { sheetsAt } from "../clashes.js";
import { snapshot } from "../samples.js";

export const [files, html] = await Promise.all([sheetsAt(new URL("../../", import.meta.url)), (await fetch("../index.html")).text()]);
// The parts come before the styles, as in page.css.
export const { "page.css": css, ...parts } = files, imported = Object.values(parts);
// Nothing here is pointed at, or reached with the keyboard. An example says so with a class instead,
// which gets the rules that the page has for it.
const acted = rules => rules.replaceAll(":hover", ":is(:hover, .hovered)").replaceAll(":focus-visible", ":is(:focus-visible, .focused)");
export const sheets = [...imported, css].map(rules => {
  const made = new CSSStyleSheet();
  made.replaceSync(acted(rules));
  return made;
}), sheet = sheets.at(-1);
const page = new DOMParser().parseFromString(html, "text/html");
searchField(page.getElementById("browse"));
for (const image of page.images) image.setAttribute("src", `../${image.getAttribute("src")}`);
// What the parts ask trib serve for is answered here, so nothing leaves this page.
export const answers = {};
globalThis.fetch = async path => {
  const answer = answers[String(path).split("?")[0].split("/").at(-1)];
  return answer == null ? new Response("can’t read the repository", { status: 500 }) : new Response(typeof answer === "string" ? answer : JSON.stringify(answer));
};
// As the page is when it opens, except for what an example says.
export const looking = (change, make) => {
  Object.assign(view, { show: "", track: "", stage: "", commit: "", find: "", by: "", me: "", open: new Set(), unfold: new Set() }, change);
  return make();
};
export const place = (tag, id, ...children) => Object.assign(el(tag, "", ...children), { id });
export const svg = id => Object.assign(document.createElementNS("http://www.w3.org/2000/svg", "svg"), { id });
export const opened = (selector, nodes) => {
  for (const n of nodes.filter(Boolean)) for (const d of [n, ...n.querySelectorAll("details")].filter(d => d.matches("details"))) if (d.matches(selector)) d.open = true;
  return nodes;
};
// A part of index.html, with what the page would put in it.
export const own = (selector, change = () => {}) => {
  const node = document.importNode(page.querySelector(selector), true);
  node.hidden = false;
  change(node);
  return node;
};
// What is above the page shows here in its place.
export const above = node => {
  node.removeAttribute("popover");
  Object.assign(node.style, { position: "static", width: "fit-content" });
  return node;
};
export const listed = nodes => place("section", "pane", place("div", "list", ...nodes.filter(Boolean)));
export const state = data => () => {
  const h = headline(data()), node = place("section", "state", ...drawHeadline(h).filter(Boolean));
  if (h.bad) node.className = "bad";
  return node;
};
export const stream = (data, options = {}) => box => looking(options.view, () => {
  const d = data(), lanes = own("#lanes"), flow = place("div", "flow", lanes, svg("dots"), place("div", "bands"), place("div", "log"), Object.assign(place("p", "tip"), { hidden: true }));
  riverKey(lanes.querySelector("#symbols"));
  lanes.querySelector("#by").value = options.by ?? "";
  flow.style.maxWidth = "27rem";
  box.append(flow);
  const [dots, bands, log, tip] = [...flow.children].slice(1), pieces = piecesOf(d), upper = options.upper === false ? [] : upperOf(d, pieces, view.show);
  const plan = drawStream({ flow, dots, bands, log, heads: lanes.querySelector("#heads") }, d, upper, logOf(d, view.me), { chosen: view.show || null, lit: options.lit, lanes: options.by && lanesOf(groupsFor(d, pieces, options.by), options.by) });
  for (const [state, where] of Object.entries(options.rows ?? {})) for (const n of flow.querySelectorAll(where)) n.classList.add(state);
  const under = plan.dots.find(o => o.name === options.tip);
  if (!under) return;
  under.node.classList.add("pointed");
  tip.hidden = false;
  tip.replaceChildren(...tipOf(under, plan));
  Object.assign(tip.style, { left: `${Math.min(under.x + 10, flow.clientWidth - tip.offsetWidth)}px`, top: `${under.y + 12}px` });
});
export const button = (className, label, change) => Object.assign(el("button", className, label), { type: "button", ...change });
export const quiet = snapshot;
