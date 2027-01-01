import { view as workers, viewOne as oneWorker } from "../../workers.js";
import { ago, crew, onDemand, pooled, sharedPool, workerName } from "../samples.js";
import { listed } from "./tools.js";

export default {
  name: "Worker list",
  about: "What each worker runs, and what waits.",
  code: "workers.js view",
  examples: [
    ["Connected and on demand", () => listed(workers(pooled(onDemand())))],
    ["On demand only", () => listed(workers(pooled({ ...onDemand(), workers: [], wanted: undefined, next: [], waiting: {} })))],
    ["One connected worker", () => listed(oneWorker(pooled(), workerName(0)))],
    ["One on-demand worker with running and queued jobs", () => listed(oneWorker(pooled(onDemand()), "on-demand/cloud"))],
    ["Busy", () => listed(workers(pooled()))],
    ["Shared with other projects", () => listed(workers(pooled(sharedPool())))],
    ["Sixteen workers", () => listed(workers(pooled(crew(16))))],
    ["More parts than workers", () => listed(workers(pooled({ crowded: 4, room: 2 })))],
    ["No worker takes a check", () => listed(workers(pooled({ waiting: { soak: 1 }, no_taker: ["soak"], next: [{ check: "soak", kind: "soak", commit: "", since: ago(131) }] })))],
    ["No workers", () => listed(workers(pooled({ wanted: undefined, workers: [] })))],
  ],
};
