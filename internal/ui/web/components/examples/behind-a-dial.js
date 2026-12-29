import * as behind from "../../behind.js";
import { offers } from "../../offers.js";
import { landedBefore, recentLandings, states } from "../samples.js";
import { opened, place } from "./tools.js";

const deep = (dial, data = states.times, was = landedBefore) => () => {
  const box = place("div", "list"), d = data();
  behind.show(was());
  box.append(...behind.view(d, dial, offers(d)));
  return place("section", "pane", box);
};

export default {
  name: "Behind a dial",
  about: "What somebody gets who picks one: what it comes from now and what to do, and how it was before.",
  code: "behind.js, parts/causes.js, history.js, parts/chart.js",
  examples: [
    ["Since queue moved", deep("landing", states.broken)],
    ["Time to land", deep("wait")],
    ["Landing data", () => opened(".readings", [deep("wait", states.times, recentLandings)()])[0]],
    ["Time to land is off", deep("wait", states.slow)],
    ["Nothing lands", deep("landing", states.outage)],
    ["Check duration", deep("checks")],
    ["Only later checks ran", deep("checks", states.times, () => ({ ...landedBefore(), landings: [] }))],
    ["Runs that landed", deep("first")],
    ["What is flaky", deep("first", states.flaky)],
    ["Newest version", deep("ready", states.stageFailed)],
    ["Newest version, being checked", deep("ready", states.busy)],
    ["Releases ready for two environments", deep("ready", states.environments)],
    ["A new project", deep("wait", states.young, () => ({ landings: landedBefore().landings.slice(-1), checks: ["test"], later: [], last: {}, failed: [] }))],
    ["Nothing landed yet", deep("checks", states.idle, () => ({ landings: [], checks: ["test"], later: [], last: {}, failed: [] }))],
    ["It can’t be had", deep("wait", states.healthy, () => null)],
  ],
};
