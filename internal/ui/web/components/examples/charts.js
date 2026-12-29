import { kinds } from "../../history.js";
import { key, scatter, strip } from "../../parts/chart.js";
import { el } from "../../words.js";

export default {
  name: "Charts",
  about: "Charts know nothing about what they show. A note about the highest dot is beside it, on the side with room.",
  code: "parts/chart.js",
  examples: [
    ["Dots, with a note", () => scatter({ says: "How long checks took", dots: [.1, .3, .5, .82].map(x => ({ x, y: x })), lines: [], levels: [{ y: .5, text: "5m" }], marks: [{ x: .1, text: "Mon" }], note: { x: .82, y: .82, text: "8m 12s" } })],
    ["Parts of a time", () => el("div", "", strip("Where time went", kinds.map(([kind]) => ({ kind, size: 1 / kinds.length }))), key(kinds))],
  ],
};
