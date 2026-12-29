import { checksOf } from "../../parts/checks.js";
import { ago } from "../samples.js";

export default {
  name: "Checks",
  about: "Beside each other, because most of them only passed.",
  code: "parts/checks.js checksOf",
  examples: [
    ["All states", () => checksOf([
    { name: "vet", state: "passed", seconds: 12 }, { name: "format", state: "passed", evidence: "0002".repeat(10) }, { name: "test", state: "running", started: ago(74) }, { name: "soak", state: "waiting" }, { name: "lint", state: "failed", seconds: 41 }])],
  ],
};
