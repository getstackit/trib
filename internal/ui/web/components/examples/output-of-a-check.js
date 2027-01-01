import { fill } from "../../output.js";
import { ago, workerName } from "../samples.js";
import { own } from "./tools.js";

const output = (check, text, state = "") => () => own("#output", n => fill(n, check && { name: "test", for: "fast", on: workerName(0), started: ago(40), ...check }, text, state));

export default {
  name: "Output of a check",
  about: "What a check prints while it runs. It is there once somebody picks the check’s name.",
  code: "output.js fill",
  examples: [
    ["Running", output({ state: "running" }, "=== RUN   TestCart\n--- PASS: TestCart (0.02s)\n=== RUN   TestCheckout\n    waiting for the payment service\n")],
    ["Nothing yet", output({ state: "running" }, "")],
    ["It failed", output({ state: "failed", seconds: 41 }, "--- FAIL: TestCheckout (30.00s)\n    no answer from the payment service\nFAIL\n")],
    ["Trib watch is away", output({ state: "running" }, "=== RUN   TestCart\n", "away")],
    ["It isn’t kept any more", output(null, "", "gone")],
  ],
};
