import { el } from "../../words.js";

export default {
  name: "Corners",
  about: "Boxes, buttons, fields and labels share one. What is above the page is a little rounder.",
  code: "--round, --soft",
  examples: [
    ["", () => { const node = el("div", ""); Object.assign(node.style, { width: "8rem", height: "4rem", background: "var(--shoal)", borderRadius: "var(--round)" }); return node; }],
  ],
};
