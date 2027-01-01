// Work waits longer than usual, or can’t land.
import { dials, minutes, named, snapshot } from "../project.js";
import { busy } from "../work.js";

// What trib finds behind a dial, in its own words.
const crowded = [
  { kind: "busy", what: "5 runs are being checked side by side, but the 2 workers have room only for 4 checks at once. So 13 checks wait.",
    do: "If nothing more is handed over, these are through in about 6m. If this happens often during failure isolation, lower -split-concurrency or add a worker.", show: "checking" },
  { kind: "turn", what: "2 pieces of work have passed their checks and wait for the run that is landing now, which has taken 1m 46s so far. Only one lands at a time.",
    do: "The next batch can use these results if the current batch lands as expected.", show: "checking" }];
const retried = { kind: "retrying", what: "trib keeps trying the same work and stops each time, 28 times so far. It says “context canceled”.",
  do: "Look for that message in the log of trib watch. If it isn’t about the work, starting trib watch again can help.", show: "checking" };
const triedAgain = { kind: "failing", what: "10 of the last 10 runs failed, so their work was tried again. test failed in 10 of them.",
  do: "Look at what test printed. If it says the same for different work, the cause is on the branch or on the workers.", show: "run 7c1" };
const soaking = { kind: "stage", what: "soak failed 3 times.", do: "Look at what it printed, below. Mend that on the branch, or take out the change that broke it.", show: "stage soak" };

export default {
  slow: () => busy(d => { d.dials = dials({ wait: { value: 1053, off: true, since: minutes(42), why: crowded[0].what, causes: crowded }, checks: { value: 206, limit: 342, causes: [crowded[0]] } }); }),
  outage: () => busy(d => {
    d.dials = dials({ landing: { value: 187200, off: true, since: minutes(3120), why: retried.what, causes: [retried] },
      wait: { value: 187500, off: true, since: minutes(3110) }, checks: { value: undefined }, first: { value: 0, off: true, since: minutes(3119), why: triedAgain.what, causes: [triedAgain] },
      ready: { value: 2460, off: true, since: minutes(41), why: soaking.what, causes: [soaking] } });
  }),
  stopped: () => snapshot((d, { at, queue }) => { queue.stopped = { checks: ["test"], commit: at(0), since: minutes(7) }; }),
  paused: () => {
    const d = busy();
    d.queue.pause = { landing: { by: named.ann, why: "moving the database", time: minutes(12) } };
    d.dials = d.dials?.map(m => m.name === "landing" ? { ...m, value: 0, off: false, causes: undefined } : m);
    return d;
  },
  pausedNew: () => snapshot((d, { queue }) => { queue.pause = { new: { by: named.ann, why: "last changes before the release", time: minutes(12) } }; }),
  pausedAll: () => snapshot((d, { queue }) => { queue.pause = { landing: { by: named.ann, why: "moving the database", time: minutes(12) }, new: { by: named.max, time: minutes(3) } }; }),
};
