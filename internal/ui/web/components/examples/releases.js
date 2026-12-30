import * as releases from "../../releases.js";
import { released } from "../samples.js";
import { answers, listed, looking, opened, quiet } from "./tools.js";

const went = (more, open = ".none") => () => looking({}, async () => {
  const d = quiet(), all = released(d, more);
  Object.assign(answers, { "releases.json": all });
  await releases.follow("production", d, () => {});
  return listed(opened(open, releases.listOf(all)));
});

export default {
  name: "History of a channel",
  about: "What went to a channel, newest first, and what each promotion changed there. The black dot is what people use now.",
  code: "releases.js listOf",
  examples: [
    ["All", went()],
    ["One opened", went({}, "[data-key='release p7']")],
    ["Went back, and a hotfix", went({ older: 0 }, "[data-key='release p4'], [data-key='release p5']")],
    ["It failed, or can’t be told", went({ older: 0 }, "[data-key='release p6'], [data-key='release p1']")],
    ["A job failed", went({ older: 0 }, "[data-key='release p6']")],
    ["None yet", went({ older: 0, releases: [] })],
  ],
};
