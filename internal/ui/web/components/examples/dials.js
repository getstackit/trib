import { dialsOf } from "../../dials.js";
import { dials as drawDials } from "../../parts/dials.js";
import { states } from "../samples.js";
import { place } from "./tools.js";

const measured = data => () => place("section", "dials", ...drawDials(dialsOf(data())));

export default {
  name: "Dials",
  about: "Whether work goes through as it should. The bar is the normal range, and the dot is how it is now. One out of its range is orange, or red if it is by far or something is broken.",
  code: "dials.js, parts/dials.js",
  examples: [
    ["Check duration selected", () => place("section", "dials", ...drawDials(dialsOf(states.busy()), "checks"))],
    ["All in range", measured(states.healthy)],
    ["Work waits long", measured(states.slow)],
    ["Nothing lands", measured(states.outage)],
    ["Nothing happened lately", measured(states.idle)],
    ["A new project, where nothing is usual yet", measured(states.young)],
  ],
};
