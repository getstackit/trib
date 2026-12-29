import { put, row } from "../../parts.js";
import { drawRiver } from "../../river.js";
import { rows } from "../../rows.js";
import { view } from "../../view.js";
import { states } from "../samples.js";
import { looking, place, quiet, svg } from "./tools.js";

const shorter = d => ({ ...d, commits: d.commits.slice(0, 8) });

const past = (data, show = "", unfold = []) => box => looking({ show, unfold: new Set(unfold) }, () => {
  const d = shorter(data()), lines = rows(d, view.unfold), river = place("div", "river", svg("water"), place("div", "rows"));
  river.classList.toggle("beside", lines.some(r => r.lane > 0 || r.shape === "quarantine"));
  box.append(place("section", "pane", river));
  put(river.lastChild, lines.map(r => row(d, r)));
  drawRiver(river.firstChild, river.lastChild, lines);
});

export default {
  name: "History",
  about: "What happened on the branch, a line for each commit.",
  code: "parts.js row, river.js",
  examples: [
    ["Healthy", past(quiet)],
    ["A commit is picked", past(quiet, `commit ${quiet().commits[1].sha}`)],
    ["A stage is picked", past(quiet, "stage production")],
    ["From a pull request that its author approved", past(quiet, `commit ${quiet().commits[3].sha}`)],
    ["From a stack of pull requests", past(quiet, `commit ${quiet().commits[4].sha}`)],
    ["Many checks, most with evidence", past(states.proven, `commit ${quiet().commits[0].sha}`)],
    ["Which ones", past(states.proven, "stage fast")],
    ["A stage failed", past(states.stageFailed, "stage soak")],
    ["Being checked", past(states.waiting)],
    ["Broken", past(states.broken)],
    ["The cause is known", past(states.found)],
    ["Repaired", past(states.repaired)],
    ["In quarantine", past(states.quarantine)],
    ["Production runs a hotfix", past(states.hotfix)],
  ],
};
