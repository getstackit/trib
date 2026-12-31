import { offers } from "../../offers.js";
import { offeredShort } from "../../parts.js";
import { states } from "../samples.js";
import { listed } from "./tools.js";

const offer = data => () => listed(offers(data()).map(offeredShort));

export default {
  name: "Promote",
  about: "What runs in a channel and what can go there next.",
  code: "parts.js offeredShort",
  examples: [
    ["Up to date", offer(states.current)],
    ["A hotfix and main are ready", offer(states.hotfixReady)],
    ["A promotion would send back a hotfix", offer(states.hotfixChecked)],
    ["Nothing is ready", offer(states.nothingReady)],
    ["Deploying failed", offer(states.deployFailed)],
    ["A request is refused during a deployment", offer(states.deployRefused)],
  ],
};
