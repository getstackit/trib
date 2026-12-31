// Going back is a process of its own. It starts from what ran in an environment before, and
// a release starts from what is ready. Picking one leads to its review, which says what that takes away.
import { resource } from "./request.js";
import { below } from "./address.js";
import { lastDeployment, underWay } from "./deployment.js";
import { releasesButton } from "./lists.js";
import { dot, line } from "./parts/line.js";
import { promotes } from "./parts.js";
import { age, el, short, since } from "./words.js";

// People mostly go back to one of the last few.
const atFirst = 5, step = 10;
// Some releases failed, or are newer than what runs there, so this asks for more than it shows.
const asks = () => Math.max(20, 2 * most);
const answer = resource("Can’t get what ran before: ");
let most = atFirst, showing = "";

const stageAt = (data, name) => data.stages.find(s => s.name === name);

// canGoBack says whether trib could put something older in an environment.
export const canGoBack = s => Boolean(s?.environment?.deploys && s.environment.running);

// earlier returns the versions that ran in an environment and are older than the one there now, the
// latest first and each once, with how many seconds it ran. A version that somebody went back
// from isn't older, so it is a release again.
export function earlier(releases, { running, hotfix }, commits) {
  const place = sha => commits.findIndex(c => c.sha === sha);
  const base = place(running) < 0 && hotfix?.base ? hotfix.base : running, now = place(base);
  // A commit that isn't in the report is older than all that are.
  const newer = new Set(commits.slice(0, now < 0 ? commits.length : now).map(c => c.sha));
  // A hotfix isn't on the branch, so what it was put on says where it is.
  for (const r of releases.toReversed()) if (r.hotfix && r.commit !== running && (r.from === running || newer.has(r.from))) newer.add(r.commit);
  const done = releases.filter(r => r.state === "done" && r.ended), seen = new Set([running]), found = [];
  done.forEach((r, i) => {
    if (seen.has(r.commit) || newer.has(r.commit)) return;
    seen.add(r.commit);
    found.push({ ...r, ran: i ? (new Date(done[i - 1].ended) - new Date(r.ended)) / 1000 : 0 });
  });
  return found;
}

// follow gets what ran there, and again once something else runs.
export function follow(stage, data, changed) {
  if (!stage) return answer.stop();
  if (stage !== showing) most = atFirst;
  showing = stage;
  const e = stageAt(data, stage).environment;
  const p = lastDeployment(e);
  return answer.load(JSON.stringify([stage, asks(), e.running, p?.id, p?.commit, p?.state, p?.ended]), below(`releases.json?${new URLSearchParams({ stage, most: asks() })}`), changed, stage);
}

export function act(changed) {
  most += step;
  changed();
}

function version(stage, r) {
  const b = promotes(el("button", "go", "Review"), { stage }, r.commit, `back ${r.commit}`);
  b.setAttribute("aria-label", `Review going back to ${short(r.commit)}`);
  return line("div", { sign: dot(r.hotfix ? "hotfix" : "landed"), title: r.title || short(r.commit), loud: true, end: b,
    by: [short(r.commit), r.hotfix && "hotfix", r.ran > 0 && `ran for ${age(r.ran)}`, `deployed ${age(since(r.ended))} ago`].filter(Boolean).join(" · ") });
}

export function view(data, name) {
  const s = stageAt(data, name), e = s.environment, report = answer.value?.stage === name ? answer.value : null;
  const title = el("h2", "", `Roll back ${name}`), now = data.commits.find(c => c.sha === e.running) ?? e.hotfix?.fixes?.find(f => f.sha === e.running);
  const runs = el("div", "version-info", el("span", "detail", `Runs ${short(e.running)}${now ? ` · ${now.title}` : ""}`), releasesButton(name));
  if (!report) return [title, runs, el("p", "none", answer.problem || "Loading")];
  if (underWay(data, s)) return [title, runs, el("p", "why", `Something is being deployed to ${name} now. Wait until that is over.`)];
  const found = earlier(report.releases, e, data.commits);
  const older = report.older || found.length > most ? Object.assign(el("button", "fold", "Show older"), { type: "button" }) : null;
  if (older) older.dataset.do = older.dataset.key = "older";
  return [title, runs, answer.problem ? el("p", "why", answer.problem) : null,
    ...found.length ? [el("h3", "part", "Go back to"), ...found.slice(0, most).map(r => version(name, r))]
      : [el("p", "none", report.older ? `None of the last ${report.releases.length} releases is older than this.` : `trib hasn’t deployed anything older to ${name}.`)],
    older];
}
