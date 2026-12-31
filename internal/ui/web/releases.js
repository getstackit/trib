// Shows what went to an environment, a line for each promotion, and what each one changed there.
// It comes from releases.json.
import { deploymentJobs, lastDeployment } from "./deployment.js";
import { resource } from "./request.js";
import { below } from "./address.js";
import { more } from "./lists.js";
import { opens } from "./parts/commit.js";
import { dot, line } from "./parts/line.js";
import { change } from "./promote.js";
import { el, plural, short } from "./words.js";

const atFirst = 20, step = 50;
const answer = resource("Can’t get the releases: ");
let most = atFirst, showing = "";

// stageOf is the stage that a view is about, if it is one of these.
export const stageOf = (data, show) => show.startsWith("releases ") ? data.stages.find(s => s.name === show.slice(9) && s.environment)?.name ?? "" : "";

// newsOf changes when there is something new to ask for.
const newsOf = (stage, data) => {
  const e = data.stages.find(s => s.name === stage).environment, p = lastDeployment(e);
  return JSON.stringify([stage, most, e.running, p?.id, p?.commit, p?.state, p?.ended, p?.why, p?.url, p?.jobs]);
};

// follow gets the list, and again once something was promoted.
export function follow(stage, data, changed) {
  if (!stage) return answer.stop();
  if (stage !== showing) most = atFirst;
  showing = stage;
  const url = below(`releases.json?${new URLSearchParams({ stage, most })}`);
  return answer.load(newsOf(stage, data), url, changed, stage);
}

// act shows more of the list.
export function act(changed) {
  most += step;
  changed();
}

const at = r => new Date(r.ended ?? r.accepted);
const hour = r => at(r).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });

// dayOf names the day of a release, for the heading above all of that day.
export function dayOf(time, now = new Date()) {
  const t = new Date(time), days = n => new Date(now.getFullYear(), now.getMonth(), now.getDate() - n).toDateString();
  if (t.toDateString() === days(0)) return "Today";
  if (t.toDateString() === days(1)) return "Yesterday";
  return t.toLocaleDateString([], { weekday: "long", day: "numeric", month: "long", ...t.getFullYear() === now.getFullYear() ? {} : { year: "numeric" } });
}

// sums says in a few words what became of a release and how much it changed.
export function sums(r) {
  const n = r.changes.length, gone = r.removed.length;
  return [{ failed: "failed", deploying: "being deployed" }[r.state] ?? (r.runs ? "runs now" : ""),
    r.hotfix ? "hotfix" : "", n || !gone ? "" : "went back",
    r.unknown ? "" : n ? plural(n, "change") : gone ? `took away ${plural(gone, "change")}` : "nothing new"].filter(Boolean).join(" · ");
}

const parts = values => Object.entries(values ?? {}).filter(([name]) => !name.endsWith("_url")).sort(([a], [b]) => a < b ? -1 : 1);

// gave says what whoever promoted a release said, such as its version, and what its steps gave, such as its package. Only the start of a long hash
// says something to a person, and an address is for following a deployment.
export const gave = r => [...parts(r.with), ...parts(r.rollout?.given)]
  .map(([name, value]) => `${name.replaceAll("_", " ")} ${/^(sha256:)?[0-9a-f]{40,}$/.test(value) ? short(value.replace("sha256:", "")) : value}`).join(", ");

// page leads to what came of what they said, such as the release of that version.
function page(r) {
  if (!r.with || !/^https:\/\//.test(r.url ?? "")) return null;
  const a = el("a", "", r.state === "done" ? "Open it" : "View deployment");
  a.href = r.url;
  return a;
}

const titles = {
  done: { brought: "Brought", removed: "Took away" },
  deploying: { brought: "Brings", removed: "Takes away" },
  failed: { brought: "Would have brought", removed: "Would have taken away" },
};

function release(r) {
  const within = `release ${r.id} `, look = r.state === "deploying" ? "ready" : r.state === "failed" ? "closed" : r.runs ? "runs" : r.hotfix ? "hotfix" : "landed";
  const over = r.state === "done", words = titles[r.state] ?? titles.done, part = (title, all) => all.length ? [title ? el("h4", "part", title) : null, ...all.map(c => change(c, within))] : [];
  const d = more(within.trim(), line("summary", { sign: dot(look), title: r.title || short(r.commit), by: sums(r), time: hour(r) }),
    el("p", "detail", `${short(r.commit)}${r.from ? `, instead of ${short(r.from)}` : ""}${r.by ? ` · promoted by ${r.by}` : ""}`),
    gave(r) ? el("p", "detail", `With ${gave(r)}`, page(r) ? " · " : null, page(r)) : null,
    r.why ? el("p", "why", `${r.why}.`.replace(/[.]{2}$/, ".")) : null,
    deploymentJobs(r),
    r.unknown ? el("p", "detail", `trib can’t say what it changed: ${r.unknown}.`) : null,
    ...part(over && !r.removed.length ? "" : words.brought, r.changes), ...part(words.removed, r.removed),
    r.unknown || r.from === r.commit ? null : !r.from ? null : opens(`${r.from}..${r.commit}`, "View all code"));
  d.className = "piece";
  return d;
}

// listOf draws the list.
export function listOf(report) {
  const nodes = [el("h2", "", `${report.stage} history`)];
  let day = "";
  for (const r of report.releases) {
    if (dayOf(at(r)) !== day) nodes.push(el("h3", "part", day = dayOf(at(r))));
    nodes.push(release(r));
  }
  if (!report.releases.length) nodes.push(el("p", "none", `trib hasn’t deployed anything to ${report.stage} yet.`));
  if (report.older) {
    const b = Object.assign(el("button", "fold", `Show ${Math.min(report.older, step)} older`), { type: "button" });
    b.dataset.do = b.dataset.key = "older";
    nodes.push(b);
  }
  return nodes;
}

export const view = stage => answer.value?.stage === stage ? [...listOf(answer.value), answer.problem ? el("p", "why", answer.problem) : null]
  : [el("h2", "", `${stage} history`), el("p", "none", answer.problem || "Loading")];
