import * as rollback from "../../rollback.js";
import { released, states } from "../samples.js";
import { answers, listed, quiet } from "./tools.js";

const before = (data, more) => async () => {
  const d = data();
  Object.assign(answers, { "releases.json": more === undefined ? released(d) : more && { ...released(d), ...more } });
  rollback.follow("", d);
  await rollback.follow("production", { ...d, stages: d.stages.map(s => ({ ...s, environment: s.environment && { ...s.environment, promotions: [{ state: String(Math.random()) }] } })) }, () => {});
  return listed(rollback.view(d, "production"));
};

export default {
  name: "Rolling back",
  about: "What ran in an environment before, to go back to. A review of what that takes away follows.",
  code: "rollback.js view",
  examples: [
    ["What ran before", before(quiet)],
    ["Nothing older", before(quiet, { releases: [], older: 0 })],
    ["Something is being deployed", before(states.deploying)],
    ["Loading failed", before(quiet, null)],
  ],
};
