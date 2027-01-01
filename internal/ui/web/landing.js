// Draws a landing run: when it lands or what became of it, how each check went, and the work. What
// lands now is such a run too, and more is known about that than its events say.
import { grouped, heading, packs } from "./lists.js";
import { gauges } from "./parts/gauges.js";
import { chevron, dot, line } from "./parts/line.js";
import { isComplete, landingRun } from "./events.js";
import { againOf, failedRun, headlineOf, noteOf, outcomeOf } from "./runs.js";
import { about, runsOf } from "./work.js";
import { age, clock, el, length, list, plural, short, since } from "./words.js";
import { overdue, usualOf } from "./workers.js";

const seconds = c => c.state === "running" ? since(c.started) : c.seconds ?? 0;
const isLate = c => c.state === "running" && overdue(c.typical_seconds, seconds(c));
const namesOf = checks => list(checks.map(c => c.name));

// leadOf says when all of it lands, or what is in the way of that.
export function leadOf(data, pieces, checks, n) {
  const q = data.queue, { left, broke } = runsOf(data, pieces), all = n > 1 ? `All ${n} land` : "It lands";
  if (q.stopped || q.error) return "Nothing can land now";
  if (broke.length) return `${list(broke)} failed`;
  if (q.pause?.landing) return `Paused by ${q.pause.landing.by}`;
  if (left != null) return `${all} in ${about(left)}`;
  const ends = checks.filter(c => c.state === "running"), rest = ends.length ? ends : checks.filter(c => c.state === "waiting");
  if (!rest.length) return checks.length ? `${all} any moment now` : "";
  const how = ends.length && ends.every(isLate) ? ", slower than usual" : rest.every(c => c.again?.length) ? ", which started again" : "";
  return `Waiting for ${namesOf(rest)}${how}`;
}

// nextOf leads to what is checked after this.
function nextOf(pieces) {
  const n = pieces.filter(p => p.state === "ready").length;
  if (!n) return [];
  const b = line("button", { sign: dot("ready"), title: `${plural(n, "piece")} of work`, by: "queued", end: chevron(), loud: true });
  b.type = "button";
  b.dataset.show = "line";
  b.dataset.key = "next";
  return [heading("Next"), b];
}

function link(text, show, key) {
  const b = el("button", "fold", text);
  b.type = "button";
  b.dataset.show = show;
  b.dataset.key = key;
  return b;
}

// notes are what there is to say below a check: each time that it started again, and why.
const notes = c => (c.again ?? []).map(a => [againOf(a), ...a.worker ? [" · ", link(`worker ${a.worker.split("-").at(-1)}`, `worker ${a.worker}`, `lost ${c.name} ${a.worker}`)] : []]);

const drawn = checks => gauges(checks.map(c => ({ ...c, took: seconds(c), late: isLate(c), notes: c.state === "running" && c.recheck ? [c.recheck, ...notes(c)] : notes(c) })));
const usually = checks => checks.some(c => c.typical_seconds && !c.reused && !c.evidence) ? el("span", "detail usually", el("b", ""), "usual time") : null;
const measured = checks => checks.length ? [el("h3", "part measured", el("span", "", "Checks", el("span", "detail", ` ${checks.filter(c => c.state === "passed").length} of ${checks.length} passed`)), usually(checks)), drawn(checks)] : [];

// around leads to the runs before and after this one, and to the commit that it began on.
function around(run) {
  const named = id => {
    const other = landingRun(id); // it may not be here
    return link(other ? headlineOf(other) : "An earlier run", `run ${id}`, `to ${id}`);
  };
  const part = (name, ...all) => [heading(name), el("ul", "around", ...all.map(one => el("li", "", one)))];
  return [...run.checked.length ? part("Checked in", ...run.checked.map(named)) : [],
    ...run.into.length ? part(failedRun(run) ? "Tried after this one failed" : "What came next", ...run.into.map(named)) : [],
    ...run.from ? part("Split from", named(run.from)) : [],
    ...run.base ? part("Started from", [link(short(run.base), `commit ${run.base}`, `base ${run.id}`), el("span", "detail", ` at ${clock(run.began)}`)]) : []];
}

const names = { landed: "Landed", running: "Checking", passed: "Passed", interrupted: "Interrupted", postponed: "To try again" };

// becameOf says in one line how a run ended, if its heading doesn't say all.
function becameOf(run) {
  const n = run.work.length, landed = run.work.filter(w => w.how === "landed").length, failed = run.failed.length ? `${list(run.failed)} failed` : "It couldn’t land";
  const waiting = run.checks.filter(c => c.state !== "passed");
  return { landed: landed < n ? `${landed} of ${n} landed` : "", passed: run.into.length ? "" : "Passed, to land next", split: `${failed}, so TRIB tried fewer together`, failed,
    stopped: `${failed}, and so does the branch by itself`, interrupted: "TRIB stopped before this was over", running: waiting.length ? `Waiting for ${namesOf(waiting)}` : "It lands any moment now" }[run.state] ?? "It has to be tried again";
}

// pieceOf is work that a run was about. What landed leads to its commit.
function pieceOf(w, run) {
  const b = line(w.commit && w.how === "landed" ? "button" : "div", { sign: dot({ landed: "landed", returned: "trouble", held: "held" }[w.how] ?? (run.state === "running" ? "checking" : "closed")), title: w.title, by: [w.by, outcomeOf(w, run)].filter(Boolean).join(" · "), time: w.how === "landed" ? short(w.commit) : "", loud: true });
  if (b.matches("button")) Object.assign(b, { type: "button" }).dataset.show = b.dataset.key = `commit ${w.commit}`;
  return [b, w.why && w.why !== run.why ? el("p", "why reason", w.why) : null];
}

// landingOf draws the run with this id. While that is what lands now, it is the same as Landing.
export function landingOf(id, data, stretch, pieces) {
  if (stretch?.pieces[0]?.run === id) return landing(data, stretch, pieces, "");
  const run = landingRun(id), title = (name, more) => el("h2", "", name, el("span", "detail", more));
  if (!run) return [title("Landing run", ""), el("p", "none", isComplete() ? "That landing run was too long ago, so what it did isn’t kept any more." : "Loading")];
  const n = run.work.length, gate = data.stages.find(s => !s.environment)?.name, over = run.state !== "running", lead = becameOf(run);
  const checks = run.checks.map(c => ({ ...c, typical_seconds: usualOf(data, { check: c.name, kind: gate }), said: over && c.state === "waiting" ? noteOf(c) : "", failedFirst: c.failed > 0 && c.state === "passed" }));
  return [title(names[run.state] ?? "Didn’t land", ` ${[n > 1 ? `${n} together` : "", run.seconds > 0 ? length(run.seconds) + " run" : "", clock(run.last.time)].filter(Boolean).join(" · ")}`),
    lead ? el("p", failedRun(run) ? "lead trouble" : "lead", lead) : null, run.why && !lead.startsWith(run.why) ? el("p", "why", run.why) : null,
    ...measured(checks), ...n ? [heading("Work", `${n}`), ...run.work.flatMap(w => pieceOf(w, run))] : [], ...around(run)];
}

export function landing(data, stretch, pieces, by) {
  const run = stretch.pieces[0].run && landingRun(stretch.pieces[0].run), restarts = new Map(run?.checks.map(c => [c.name, c.again]));
  const of = stretch.pieces, n = of.length, checks = of[0].running.map(c => ({ ...c, again: restarts.get(c.name) })), lead = leadOf(data, pieces, checks, n);
  const failed = checks.some(c => c.state === "failed");
  const then = n < 2 || data.queue.stopped || data.queue.error ? "" : failed ? "TRIB checks smaller parts to find the cause. The rest still lands." : "If a check fails, TRIB finds the cause and lands the rest.";
  return [el("h2", "", stretch.name, el("span", "detail", ` ${n > 1 ? `${n} together · ` : ""}${stretch.elapsed}`)),
    lead ? el("p", failed ? "lead trouble" : "lead", lead) : null, then ? el("p", "detail", then) : null,
    ...measured(checks),
    heading("Work", `${n}, by time since handed over`),
    ...by ? grouped(of, by) : packs("checking", of, p => age(since(p.time)).replace("under ", "<")), ...nextOf(pieces), ...run ? around(run) : []];
}
