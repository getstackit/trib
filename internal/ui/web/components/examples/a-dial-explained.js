import { dialsOf } from "../../dials.js";
import { explain } from "../../parts/dials.js";
import { states } from "../samples.js";
import { place } from "./tools.js";

const pointed = (dial, data) => () => {
  const node = place("div", "explain", ...explain(dialsOf(data()).find(d => d.key === dial)));
  Object.assign(node.style, { position: "static", maxWidth: "min(22rem, 100%)" });
  return node;
};

export default {
  name: "A dial explained",
  about: "What a dial says to somebody who points at it: what it measures, how that is now, and what matters most about it.",
  code: "parts/dials.js explain",
  examples: [
    ["In range", pointed("landing", states.healthy)],
    ["Off", pointed("wait", states.slow)],
    ["Near its limit", pointed("checks", states.slow)],
    ["Nothing to measure", pointed("wait", states.idle)],
    ["Nothing is usual yet", pointed("wait", states.young)],
  ],
};
