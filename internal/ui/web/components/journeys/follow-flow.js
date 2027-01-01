import { short } from "../samples.js";

export default {
  who: "Somebody who leads the work", wants: "follow it from the first change to production", state: "busy",
  steps: [
    { sees: ["In progress 6", "Queued 3", "Landing 1", "10/12 passed", "5 ahead of production", "soak: checking"] },
    { press: "Landing", sees: ["Round totals in the cart the way the receipt does", "Samuel Okafor", "test", "page"] },
    { press: "Close" },
    { press: "Show delivery dates in the basket", sees: [short(0), "landed in", "staging", "soak"] },
  ],
};
