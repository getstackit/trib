// How dots can look.
import { first } from "./work.js";

// marks has one piece of work for each look that a dot can have.
export const marks = [
  ["Not handed over", { state: "draft" }], ["Nothing new for over a day", { state: "draft", dormant: true }], ["For a person to approve", { state: "review" }],
  ["Handed back", { state: "back" }], ["Failed, or conflicts", { state: "back", trouble: "test failed" }], ["Set aside, until nothing else is to blame", { state: "aside", trouble: "test failed" }], ["Held, until something else lands", { state: "held" }],
  ["Queued", { state: "ready" }], ["Being checked", { state: "checking" }], ["Put first", { state: "ready", first }], ["Hotfix", { state: "ready", mends: "hotfix" }],
  ["Hotfix that was put first", { state: "ready", mends: "hotfix", first }], ["1 of 3 checks passed", { state: "ready", ring: { passed: 1, of: 3 } }],
  ["All checks passed", { state: "ready", ring: { passed: 3, of: 3 } }], ["Up to 50 lines", { state: "ready", lines: 10 }], ["Up to 400 lines", { state: "ready", lines: 200 }], ["More lines", { state: "ready", lines: 900 }],
].map(([name, piece]) => ({ name, piece: { lines: 200, ...piece } }));
