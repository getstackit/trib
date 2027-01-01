import { act, open as openPromotion, view as promotion } from "../../promote.js";
import { answered, manifest, short, states } from "../samples.js";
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
    ["What runs now", review(states.current)],
    ["To decide, with missing evidence", review(quiet)],
    ["Asking once more", review(quiet, {}, "sure")],
    ["Publishing a version", review(states.publishing, { look: [], changes: [] })],
    ["A version to choose", review(states.versioned)],
    ["It can’t be promoted", review(quiet, { refused: "0001 didn’t pass soak", changes: [] })],
    ["It still needs something", () => { const e = states.releaseProof().stages.at(-1).environment, [h] = e.hooks; return review(states.releaseProof, { refused: e.refused, hooks: e.hooks, look: [`${h.name} ${h.state} — ${h.reason}`, "It changes trib.yaml."] })(); }],
    ["A hotfix, with what its maker answered", async () => { const d = states.hotfixReady(), [f] = d.stages.at(-1).environment.hotfix.fixes; return review(() => d, { verification: "hotfix", ...answered(f) })(); }],
    ["What a hook said, and what it skipped", review(quiet, { look: ["migrations passed — No tables change", `soak failed when it was last run from nothing, on ${short(0)}.`],
      hooks: [{ name: "migrations", state: "passed", reason: "No tables change" }], proof: [{ name: "test", by: "commit" }, { name: "lint", by: "land" }, { name: "soak", by: "skipped" }, { name: "opens", by: "none" }] })],
    ["It got there while this was open", async () => { const d = quiet(), draw = review(() => d); await draw(); const e = d.stages.at(-1).environment; e.running = e.ready; return listed(promotion(d)); }],
    ["Going back", review(quiet, { back: true, look: [] })],
    ["Loading failed", async () => { answers["manifest.json"] = null; await new Promise(done => openPromotion("production", null, done)); return listed(promotion(quiet())); }],
  ],
};
