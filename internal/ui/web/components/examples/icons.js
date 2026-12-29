import { icon, icons } from "../../parts/icon.js";
import { el } from "../../words.js";

export default {
  name: "Icons",
  about: "For places, for kinds of things that happen, for how a check went and for what a button does. Work itself is always a dot. The words beside an icon say the same.",
  code: "parts/icon.js",
  examples: [
    ["", () => {
    const all = el("ul", "", ...icons.map(name => el("li", "", icon(name), el("span", "detail", name))));
    Object.assign(all.style, { display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(8rem, 1fr))", gap: "var(--between)" });
    for (const li of all.children) Object.assign(li.style, { display: "flex", alignItems: "center", gap: "var(--beside)" });
    return all;
  }],
  ],
};
