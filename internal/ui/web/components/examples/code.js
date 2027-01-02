import { drawCode } from "../../code.js";
import { el } from "../../words.js";
import { code } from "../samples.js";

const coded = more => async () => {
  const node = el("div", "drawer");
  await drawCode(code(more), await import("../../vendor/diffs.js"), node);
  return node;
};

export default {
  name: "Code",
  about: "What a change does to the files, in a drawer above the page. A phone gives it the whole screen. Files are closed where there are too many lines.",
  code: "code.js drawCode, parts/code.css",
  examples: [
    ["A commit", coded()],
    ["A renamed file needs approval", coded({ approval: { reason: "Review the rounding rules", files: ["checkout/NOTES.md", "checkout/basket.go"] } })],
    ["A release", coded({ range: true })],
    ["Work on a branch, cut short", coded({ branch: "cart/total", cut: true })],
    ["Nothing changed", coded({ range: true, diff: "" })],
  ],
};
