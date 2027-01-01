import { el } from "../../words.js";
import { places } from "../../workers.js";
import { crew, onDemand, pool, pooled, sharedPool } from "../samples.js";

function worker(data) {
  return () => {
    const band = el("div", "band", ...places(data()).nodes);
    band.style.cursor = "default";
    return band;
  };
}

export default {
  name: "Workers",
  about: "A square for each check that can run at once, those of one worker together. It fills up until the check has run for as long as it usually does.",
  code: "workers.js places",
  examples: [
    ["Busy", worker(pooled)],
    ["Shared with other projects", worker(() => pooled(sharedPool()))],
    ["One running on demand", worker(() => pooled({ on_demand: onDemand().on_demand.slice(0, 1) }))],
    ["Missing adapter", worker(() => pooled(onDemand()))],
    ["Four workers, one is very slow", worker(() => pooled(crew(4)))],
    ["Sixteen", worker(() => pooled(crew(16)))],
    ["Sixty, a square for each", worker(() => pooled(crew(60)))],
    ["More than can be drawn", worker(() => pooled(crew(200)))],
    ["One is starting", worker(() => pooled({ workers: pool().workers.slice(1), waiting: {} }))],
    ["None", worker(() => pooled({ wanted: undefined, workers: [] }))],
  ],
};
