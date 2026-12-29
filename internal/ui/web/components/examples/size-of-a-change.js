import { line } from "../../parts/line.js";
import { stats } from "../../parts/stats.js";
import { el } from "../../words.js";
import { listed } from "./tools.js";

export default {
  name: "Size of a change",
  about: "Its files, and the lines that it adds and cuts, in the colors of a diff. What is zero is left out.",
  code: "parts/stats.js",
  examples: [
    ["In a list", () => listed([[8, 178, 28], [1, 6, 6], [1, 2, 0], [3, 0, 41], [2, 0, 0], [127, 12345, 9876]].map(([files, added, cut]) => line("div", { title: "Share deployment comparisons between promotion previews", by: [stats({ files, added, cut })], time: "7m" })))],
    ["In a sentence", () => el("p", "detail", "5 changes · ", stats({ files: 32, added: 371, cut: 184 }))],
  ],
};
