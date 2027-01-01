import { short } from "../samples.js";

export default {
  who: "Somebody whose work has landed", wants: "know whether people have it yet", state: "busy",
  steps: [
    { type: "#28", sees: ["1 match", "Cache the price list for an hour instead of until midnight", "in staging"], hides: ["in production"] },
    { type: short(6), sees: ["1 match", "in production"] },
    { type: "declined", sees: ["1 match", "Say which card was declined, and what the bank said about it"] },
    { press: "Say which card was declined, and what the bank said about it", sees: [short(2), "landed in ", "in staging"] },
  ],
};
