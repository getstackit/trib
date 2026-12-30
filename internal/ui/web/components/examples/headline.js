import { states } from "../samples.js";
import { state } from "./tools.js";

export default {
  name: "Headline",
  about: "How things are, in a few words. It is red if work can’t go on by itself, and not if it is only slow.",
  code: "parts/headline.js, rows.js headline",
  examples: [
    ["Broken", state(states.broken)],
    ["Broken, and the cause is known", state(states.found)],
    ["A later stage failed", state(states.stageFailed)],
    ["Failed when checked again, by no commit", state(states.recheckFailed)],
    ["Failed when checked again, and the cause is known", state(states.recheckFound)],
    ["Work waits long", state(states.slow)],
    ["Nothing lands", state(states.outage)],
    ["Trib watch is away", state(states.silent)],
    ["In quarantine", state(states.quarantine)],
    ["The line is stopped", state(states.stopped)],
    ["A person paused landing", state(states.paused)],
    ["New work is paused", state(states.pausedNew)],
    ["Both are paused", state(states.pausedAll)],
    ["Nothing verified yet", state(states.unverified)],
  ],
};
