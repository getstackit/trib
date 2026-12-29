import { times } from "../../parts.js";
import { states } from "../samples.js";
import { place } from "./tools.js";

export default {
  name: "Timings",
  about: "Bars, with the longest at full width.",
  code: "parts.js times",
  examples: [
    ["", () => place("div", "times", ...times(states.times()).filter(Boolean))],
  ],
};
