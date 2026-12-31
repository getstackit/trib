// The page of releases. A stage with an environment is called a channel here, because it is somewhere
// that a version goes out to, which needn’t run it. Only those get a row. Stages between them are requirements for the next
// destination. The watcher decides which commit qualifies, even after a rollback.
import { deploymentJobs, lastDeployment, waiting } from "./deployment.js";
import { runsHotfix } from "./hotfixes.js";
import { more, releasesButton, rollbackButton } from "./lists.js";
import { checksOf } from "./parts/checks.js";
import { candidates, promotes } from "./parts.js";
import { icon } from "./parts/icon.js";
import { dot, line } from "./parts/line.js";
import { offers } from "./offers.js";
import { canGoBack } from "./rollback.js";
import { troubled, why } from "./rows.js";
import { el, short } from "./words.js";

export function destinations(data) {
  const stages = data.stages.filter(s => s.environment);
  const choices = offers(data, stages);
  let start = 0;
  return stages.map((stage, i) => {
    const end = data.stages.indexOf(stage, start);
    const requires = data.stages.slice(start, end);
    start = end; // the preceding environment has to pass too
    return { stage, requires, offer: choices[i], notes: promotionNotes(stage.environment, choices[i]) };
  }).reverse();
}

// Keep the watcher's verdict. A hook can give several reasons, including
// requirements already met while another one still holds up the candidate.
function promotionNotes(e, offer) {
  const notes = offer.rest ? [offer.rest] : [];
  if (!e.ready || offer.moving) return notes;
  for (const h of e.hooks ?? []) {
    if (h.advisory || !h.reason) continue;
    const status = `${h.name} ${h.state}`;
    if (e.refused === `${status} — ${h.reason}` && offer.rest.includes(e.refused)) {
      notes[0] = offer.rest.replace(e.refused, status);
    } else if (h.state !== "passed") continue;
    else notes.push(`${status} for ${short(e.ready)}`);
    notes.push(...h.reason.split(" · "));
  }
  return notes;
}

const states = { passed: "Passed", checking: "Checking", waiting: "Waiting", failed: "Failed", stuck: "Can’t check", quiet: "Gone quiet" };

// A stage may already be checking something newer than the release candidate.
function requirement(s) {
  const latest = s.tagged ? `Newest pass ${short(s.tagged)}` : "No pass yet";
  const now = s.state !== "passed" ? [states[s.state], s.target && short(s.target)].filter(Boolean).join(" ") : "";
  return el("li", "", el("b", "", s.name), el("span", "detail", ` · ${[latest, now].filter(Boolean).join(" · ")}`),
    why(s) ? el("p", "detail", why(s)) : null, checksOf(s.checks));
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

function destination(data, { stage: s, requires, offer: o, notes }) {
  const e = s.environment;
  const live = e.running ? `${s.state === "stuck" ? "Last seen" : runsHotfix(s) ? "Running hotfix" : "Running"} ${short(e.running)}` : "Running version unknown";
  const tagged = s.tagged && s.tagged !== e.running ? `Newest pass ${short(s.tagged)}` : "";
  const look = troubled(s) ? "trouble" : s.state === "checking" ? "ready" : e.running ? "runs" : "closed";
  const checks = more(`checks ${s.name}`, el("summary", "", icon("more"), "Checks"),
    el("p", "", el("b", "", s.target ? `Checks on ${short(s.target)}` : "Channel checks")),
    checksOf(s.checks) ?? el("p", "detail", "No results yet"),
    el("p", "part", "Required for promotion"), el("ul", "requirements", ...requires.map(requirement)));
  return el("section", "environment",
    line("div", { sign: dot(look), heading: true, title: s.name, loud: true, time: states[s.state], by: [live, tagged, !e.deploys && "Deployed externally"].filter(Boolean).join(" · ") }),
    el("div", "versions",
      why(s) ? el("p", troubled(s) ? "why trouble" : "detail", why(s)) : null,
      ...(e.strays ?? []).map(v => el("p", "why trouble", `${v.service} runs ${short(v.commit)} instead of ${short(v.wants)}.`)),
      e.strays?.length && e.deploys && !o.moving ? promotes(el("button", "fold", `Review restoring ${short(e.strays[0].wants)}`), o, e.strays[0].wants, "back") : null,
      ...(e.held ?? []).map(waits),
      o.news ? el("p", "why", o.news) : null,
      o.news && !waiting(data, s.name) ? deploymentJobs(lastDeployment(e)) : null,
      o.refused ? el("p", "why", o.refused) : null,
      o.caution ? el("p", "caution", o.caution) : null,
      ...candidates(o, true),
      ...notes.map(note => el("p", "detail", note)),
      el("div", "acts", checks, e.deploys || e.promotions?.length ? releasesButton(s.name) : null, canGoBack(s) ? rollbackButton(s.name) : null)));
}

export const view = data => [el("h2", "", "Releases"), ...destinations(data).map(d => destination(data, d))];
