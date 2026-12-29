import { own } from "./tools.js";

export default {
  name: "Fields",
  code: "#find #me #by #choice",
  examples: [
    ["Search", () => own("#browse", n => { n.querySelector("input").setAttribute("value", "basket"); })],
    ["Whose work stands out", () => own(".pick:has(#me)", n => n.firstElementChild.append(new Option("Highlight my work"), new Option("Highlight ann")))],
    ["Order of a list", () => own("#lanes .pick")],
  ],
};
