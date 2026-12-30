import { act, open as openPromotion, view as promotion } from "../../promote.js";
import { answered, manifest, states } from "../samples.js";
import { answers, listed, quiet } from "./tools.js";

const review = (data, more, ...acts) => async () => {
  const d = data();
  Object.assign(answers, { "manifest.json": manifest(d, more) });
  await new Promise(done => openPromotion("production", null, done));
  for (const what of acts) {
    act(what);
    await new Promise(done => setTimeout(done, 20));
  }
  return listed(promotion(d));
};

export default {
  name: "Promotion review",
  about: "What a promotion would change, and the last question before it happens.",
  code: "promote.js view",
  examples: [
    ["Current version", review(states.current)],
    ["To decide, with missing evidence", review(quiet)],
    ["Asking once more", review(quiet, {}, "sure")],
    ["Publishing a version", review(states.publishing, { look: [], changes: [] })],
    ["A version to choose", review(states.versioned)],
    ["It can’t be promoted", review(quiet, { refused: "0001 didn’t pass soak", changes: [] })],
    ["A hotfix, with what its maker answered", async () => { const d = states.hotfixReady(), [f] = d.stages.at(-1).environment.hotfix.fixes; return review(() => d, { verification: "hotfix", ...answered(f) })(); }],
    ["Going back", review(quiet, { back: true, look: [] })],
    ["Loading failed", async () => { answers["manifest.json"] = null; await new Promise(done => openPromotion("production", null, done)); return listed(promotion(quiet())); }],
  ],
};
