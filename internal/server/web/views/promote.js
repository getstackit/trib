// @ts-check
// A review stays on one version across status updates. Once the manifest
// resolves a short or missing hash, keep that exact version in the link.
import * as review from "../promote.js";
import { promotion, view } from "../view.js";

let active;

function follow(name, data, changed) {
  if (!name) {
    active = null;
    return;
  }
  const { stage, commit } = view;
  if (active?.stage === stage && active.commit === commit) return;
  const selected = active = { stage, commit };
  review.open(stage, commit || null, () => {
    if (active !== selected || view.show !== "promote") return;
    const sha = review.shownCommit();
    if (sha && sha !== selected.commit) {
      selected.commit = sha;
      promotion(sha);
    }
    changed();
  });
}

export default {
  key: "promote",
  about: (_, selected) => ({ stage: selected.stage }),
  follow,
  act({ do: what }, value, changed) {
    if (what === "sure" || what === "no") {
      const form = document.querySelector("#list form[data-do=sure]");
      const result = review.act(what, form ? Object.fromEntries(new FormData(form)) : undefined);
      const key = what === "sure" ? "confirm" : "sure";
      document.querySelector(`#list [data-key="${key}"]`)?.focus();
      return result;
    }
    if (what !== "choose") return review.act(what);
    promotion(value, true);
    changed();
  },
  draw: page => review.view(page.data),
};
