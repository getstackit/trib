import { nextOf } from "../../next.js";
import { piecesOf } from "../../work.js";
import { states } from "../samples.js";
import { listed } from "./tools.js";

const next = data => () => { const d = data(); return listed(nextOf(d, piecesOf(d))); };

export default {
  name: "Landing next",
  about: "What lands now and after that, in order, where there is room beside the river.",
  code: "next.js",
  examples: [
    ["A few", next(states.busy)],
    ["Times are known", next(() => { const d = states.busy(); d.queue.worker.pool.waiting = {}; return d; })],
    ["Many", next(states.manySessions)],
  ],
};
