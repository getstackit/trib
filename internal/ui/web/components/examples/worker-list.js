import { view as workers } from "../../workers.js";
import { ago, crew, pooled } from "../samples.js";
import { listed } from "./tools.js";

export default {
  name: "Worker list",
  about: "What each worker runs, and what waits.",
  code: "workers.js view",
  examples: [
    ["Busy", () => listed(workers(pooled()))],
    ["Sixteen workers", () => listed(workers(pooled(crew(16))))],
    ["More parts than workers", () => listed(workers(pooled({ crowded: 4, room: 2 })))],
    ["No worker takes a check", () => listed(workers(pooled({ waiting: { soak: 1 }, no_taker: ["soak"], next: [{ check: "soak", kind: "soak", commit: "", since: ago(131) }] })))],
    ["No workers", () => listed(workers(pooled({ wanted: undefined, workers: [] })))],
  ],
};
