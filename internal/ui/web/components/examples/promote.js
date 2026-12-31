import { offers } from "../../offers.js";
import { offered, offeredShort } from "../../parts.js";
import { states } from "../samples.js";
import { place } from "./tools.js";

const offer = (data, draw = offered) => () => place("div", "offers", ...offers(data()).map(draw));

export default {
  name: "Promote",
  about: "What runs in a channel and what can go there next.",
  code: "parts.js offered, offeredShort",
  examples: [
    ["Up to date", offer(states.current)],
    ["Ready", offer(states.healthy)],
    ["An earlier commit passed", offer(states.broken)],
    ["A hotfix and main are ready", offer(states.hotfixReady)],
    ["A promotion would send back a hotfix", offer(states.hotfixChecked)],
    ["Nothing is ready", offer(states.nothingReady)],
    ["It lacks a hotfix", offer(states.lacks)],
    ["Deploying", offer(states.deploying)],
    ["A request is refused during a deployment", offer(states.deployRefused)],
    ["Deploying failed", offer(states.deployFailed)],
    ["On a phone, up to date", offer(states.current, offeredShort)],
    ["On a phone, ready", offer(states.hotfixReady, offeredShort)],
    ["On a phone, nothing is ready", offer(states.nothingReady, offeredShort)],
    ["On a phone, deploying failed", offer(states.deployFailed, offeredShort)],
    ["On a phone, a request is refused during a deployment", offer(states.deployRefused, offeredShort)],
  ],
};
