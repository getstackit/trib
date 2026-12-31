import { states } from "../samples.js";
import { stream } from "./tools.js";

export default {
  name: "Branch and stages",
  about: "Like git log with its tags. A label shows what a stage has got to, and a dashed one where it is going.",
  code: "log.js logLine",
  narrow: true,
  examples: [
    ["Checking", stream(states.waiting, { upper: false })],
    ["Deploying", stream(states.deploying, { upper: false })],
    ["Two on their way to the same commit", stream(states.together, { upper: false })],
    ["Going back to an earlier commit", stream(states.goingBack, { upper: false })],
    ["Many apps", stream(states.manyApps, { upper: false })],
    ["Many stages", stream(states.manyStages, { upper: false })],
    ["All of them", stream(states.manyStages, { upper: false, view: { open: new Set(["labels"]) } })],
    ["Broken", stream(states.broken, { upper: false })],
    ["A stage failed", stream(states.stageFailed, { upper: false })],
    ["Triaging while a newer commit is checked", stream(states.triaging, { upper: false })],
    ["Triaging, without saying how far it is", stream(states.triagingAll, { upper: false })],
    ["In quarantine", stream(states.quarantine, { upper: false })],
    ["Production runs a hotfix", stream(states.hotfix, { upper: false })],
    ["The hotfix is in main", stream(states.hotfixLanded, { upper: false })],
    ["The hotfix can’t get into main", stream(states.hotfixStuck, { upper: false })],
    ["A stage is picked", stream(states.healthy, { upper: false, view: { show: "stage production" } })],
  ],
};
