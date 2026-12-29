import { dot } from "../../flow.js";
import { el } from "../../words.js";
import { marks } from "../samples.js";
import { svg } from "./tools.js";

function dots() {
  return el("ul", "swatches", ...marks.map(m => {
    const node = svg("dots");
    node.setAttribute("viewBox", "-9 -9 18 18");
    Object.assign(node.style, { position: "static", width: "36px", height: "36px", flex: "none" });
    node.append(dot(m.piece));
    const li = el("li", "", node, el("span", "", m.name));
    Object.assign(li.style, { display: "inline-flex", alignItems: "center", gap: ".5rem", width: "15rem", padding: ".25rem 0", fontSize: "var(--text)" });
    return li;
  }));
}

export default {
  name: "Dots",
  about: "A dot is a piece of work. It is hollow until it is handed over, and larger if it changes more. The ring fills up with the checks that passed.",
  code: "flow.js dot",
  examples: [
    ["", dots],
  ],
};
