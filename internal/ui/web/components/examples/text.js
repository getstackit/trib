import { el } from "../../words.js";
import { place } from "./tools.js";

function sizes(box) {
  const lines = [["#state h2", place("div", "state", el("h2", "", "Nothing is landing"))], ["--view", place("div", "offers", el("h2", "", "production"))], ["h2", el("h2", "", "Checks")], ["--text", el("h3", "", "Show delivery dates in the basket and on the receipt")],
    ["--decision", el("span", "decision", "Review before promoting")],
    ["--small", el("span", "detail", "landed in 2m 30s")], ["code", el("code", "", "0001ab12 checkout/basket.go")]].map(([name, node]) => {
    const li = el("li", "", el("code", "", name), node);
    Object.assign(li.style, { display: "flex", flexWrap: "wrap", alignItems: "baseline", gap: "var(--near) var(--apart)", padding: ".5rem 0" });
    Object.assign(li.firstChild.style, { flex: "none", width: "9rem", color: "var(--quiet)" });
    return li;
  });
  box.append(el("ul", "", ...lines));
  for (const li of lines) li.firstChild.append(`, ${getComputedStyle(li.lastChild.firstElementChild ?? li.lastChild).fontSize}`);
}

export default {
  name: "Text",
  about: "Sizes for headlines, sections, work, details and stage labels. Who made something, how many and how long are gray, so that names stand out.",
  examples: [
    ["", sizes],
  ],
};
