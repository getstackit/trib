// The page of releases. A stage with an environment is called a channel here, because it is somewhere
// that a version goes out to, which needn’t run it. Only those get a row. Stages between them are requirements for the next
// destination. The watcher decides which commit qualifies, even after a rollback.
import { deploymentJobs, lastDeployment, waiting } from "./deployment.js";
import { runsHotfix } from "./hotfixes.js";
import { more, releasesButton, rollbackButton } from "./lists.js";
import { checksOf } from "./parts/checks.js";
import { candidates, promotes } from "./parts.js";
import { icon, mark } from "./parts/icon.js";
import { dot, line } from "./parts/line.js";
import { needsOf, offers } from "./offers.js";
import { pathTo } from "./path.js";
import { canGoBack } from "./rollback.js";
import { deploying, troubled, why } from "./rows.js";
import { el, length, short, since } from "./words.js";

export function destinations(data) {
  const stages = data.stages.filter(s => s.environment);
  const choices = offers(data, stages);
  return stages.map((stage, i) => {
    // The preceding environment has to pass too, and what comes before that is said there.
    const path = pathTo(data.stages, stage.name), start = path.findLastIndex(s => s.environment);
    return { stage, requires: path.slice(Math.max(0, start)), offer: choices[i] };
  }).reverse();
}

// need is one thing that a version waits for or has, with what it takes to get it.
function need(n) {
  const how = n.state === "running" && n.started ? `running for ${length(since(n.started))}` : n.state;
  return el("li", n.state, mark(n.state), el("b", "", n.name), el("span", "detail", ` · ${how}`), n.reason ? el("p", "detail", n.reason) : null);
}

// needed lists everything between the newest version and a destination, as long as some of it is missing.
function needed(e, name, offer) {
  const needs = offer.moving ? [] : needsOf(e);
  if (needs.every(n => n.state === "passed")) return [];
  return [el("p", "part", `Needed before ${short(e.ready)} can go to ${name}`),
    el("ul", "requirements needs", need({ name: `A pass in ${e.after}`, state: "passed" }), ...needs.map(need))];
}

const states = { passed: "Passed", checking: "Checking", waiting: "Waiting", failed: "Failed", stuck: "Can’t check", quiet: "Gone quiet" };

// A stage may already be checking something newer than the release candidate.
function requirement(s) {
  const latest = s.tagged ? `Newest pass ${short(s.tagged)}` : "No pass yet";
  const now = s.state !== "passed" ? [states[s.state], s.target && short(s.target)].filter(Boolean).join(" ") : "";
  return el("li", "", el("b", "", s.name), el("span", "detail", ` · ${[latest, now].filter(Boolean).join(" · ")}`),
    why(s) ? el("p", "detail", why(s)) : null, checksOf(s.checks));
}

// asks names a program or person that has to agree, also while there is no version to ask about.
function asks(e, name) {
  const h = e.ready ? e.hooks?.find(h => h.name === name && !h.advisory) : null;
  return el("li", "", el("b", "", name), el("span", "detail", ` · ${h ? `${h.state} for ${short(e.ready)}` : "Asked once a newer version is ready"}`));
}

// waits is for a deployment that something else started and the cloud holds.
function waits(h) {
  const see = /^https:\/\//.test(h.url ?? "") ? el("a", "", "Look at it there") : null;
  if (see) {
    see.href = h.url;
    see.append(" ", icon("leaves"));
  }
  return el("p", "why", `A deployment of ${short(h.commit)} for ${h.service}, which trib didn’t start, waits for a person’s approval. `, see);
}

function destination(data, { stage: s, requires, offer: o }) {
  const e = s.environment;
  const live = e.running ? `${s.state === "stuck" ? "Last seen" : runsHotfix(s) ? "Running hotfix" : "Running"} ${short(e.running)}` : "Running version unknown";
  const tagged = s.tagged && s.tagged !== e.running ? `Newest pass ${short(s.tagged)}` : "";
  const look = troubled(s) ? "trouble" : s.state === "checking" ? "ready" : e.running ? "runs" : "closed";
  const checks = more(`checks ${s.name}`, el("summary", "", icon("more"), "Checks"),
    el("p", "", el("b", "", s.target ? `Checks on ${short(s.target)}` : "Channel checks")),
    checksOf(s.checks) ?? el("p", "detail", "No results yet"),
    el("p", "part", "Required for promotion"), el("ul", "requirements", ...requires.map(requirement), ...(e.requires ?? []).map(name => asks(e, name))));
  return el("section", "environment",
    line("div", { sign: dot(look), heading: true, title: s.name, loud: true, time: deploying(data, s) ? "Deploying" : states[s.state], by: [live, tagged, !e.deploys && "Deployed externally"].filter(Boolean).join(" · ") }),
    el("div", "versions",
      why(s) && !deploying(data, s) ? el("p", troubled(s) ? "why trouble" : "detail", why(s)) : null,
      ...(e.strays ?? []).map(v => el("p", "why trouble", `${v.service} runs ${short(v.commit)} instead of ${short(v.wants)}.`)),
      e.strays?.length && e.deploys && !o.moving ? promotes(el("button", "fold", `Review restoring ${short(e.strays[0].wants)}`), o, e.strays[0].wants, "back") : null,
      ...(e.held ?? []).map(waits),
      o.news ? el("p", "why", o.news) : null,
      o.news && !waiting(data, s.name) ? deploymentJobs(lastDeployment(e)) : null,
      o.refused ? el("p", "why", o.refused) : null,
      o.caution ? el("p", "caution", o.caution) : null,
      ...candidates(o, true),
      o.rest && !o.needs ? el("p", "detail", o.rest) : null,
      ...needed(e, s.name, o),
      el("div", "acts", checks, e.deploys || e.promotions?.length ? releasesButton(s.name) : null, canGoBack(s) ? rollbackButton(s.name) : null)));
}

export const view = data => [el("h2", "", "Releases"), ...destinations(data).map(d => destination(data, d))];
