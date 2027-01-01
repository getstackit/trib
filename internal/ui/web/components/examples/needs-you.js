import { asksOf } from "../../asks.js";
import { needsYou } from "../../needs.js";
import { ago, busy, states, toReview } from "../samples.js";
import { listed } from "./tools.js";

const attention = (data, options) => () => listed(needsYou(asksOf(data()).filter(n => !n.said), options));

const manyLeft = () => busy((d, { queue }) => { for (const r of queue.requests) if (r.state === "returned") r.since = ago(20000); queue.branches.push(...toReview()); });

export default {
  name: "Needs you",
  about: "What needs somebody: a failed deployment, then work with the biggest blocker first, then what can be promoted. What the headline says isn’t in it.",
  code: "needs.js",
  examples: [
    ["Only flaky checks", attention(states.current)],
    ["Main is broken", attention(states.found, { said: true })],
    ["A deployment failed", attention(states.deployFailed)],
    ["A hotfix can be promoted", attention(states.hotfixReady)],
    ["trib has stopped", attention(states.silent, { said: true })],
    ["A few", attention(states.busy)],
    ["Many", attention(manyLeft)],
    ["A hotfix that can’t get into main", attention(states.hotfixStuck)],
    ["A flaky check, after all the rest", attention(states.flaky)],
    ["Pointed at in the river", () => {
      const box = attention(states.busy)();
      box.querySelector(".go[data-work]").classList.add("pointed");
      return box;
    }],
    ["On a phone", attention(states.busy, { most: 3 })],
    ["A promotion was refused", attention(states.deployRefused)],
    ["A hook holds a version until people agree", attention(states.signOff)],
    ["A hook refused a version", attention(states.refusedByHook)],
    ["A hook warns about a version", attention(states.signedOff)],
    ["The risk hook said nothing", attention(() => busy((d, { queue }) => { Object.assign(queue.requests.find(r => r.risk), { risk: undefined, reason: "risk-unknown", why: "trib-hook-owners has yet to say what this needs" }); }))],
    ["Empty", attention(states.proven)],
  ],
};
