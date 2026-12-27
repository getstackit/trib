// Draws what lands now: when that is or what it waits for, how far each check is, and the work.
import { grouped, heading, packs } from "./lists.js";
import { gauges } from "./parts/gauges.js";
import { chevron, dot, line } from "./parts/line.js";
import { about, runsOf } from "./work.js";
import { age, el, list, plural, since } from "./words.js";
import { overdue } from "./workers.js";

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
  return `Waiting for ${namesOf(rest)}${ends.length && ends.every(isLate) ? ", slower than usual" : ""}`;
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

export function landing(data, stretch, pieces, by) {
  const of = stretch.pieces, n = of.length, checks = of[0].running, lead = leadOf(data, pieces, checks, n);
  const failed = checks.some(c => c.state === "failed"), passed = checks.filter(c => c.state === "passed").length;
  const then = n < 2 || data.queue.stopped || data.queue.error ? "" : failed ? "TRIB checks smaller parts to find the cause. The rest still lands." : "If a check fails, TRIB finds the cause and lands the rest.";
  const usual = checks.some(c => c.typical_seconds && !c.reused && !c.evidence) ? el("span", "detail usually", el("b", ""), "usual time") : null;
  return [el("h2", "", stretch.name, el("span", "detail", ` ${n > 1 ? `${n} together · ` : ""}${stretch.elapsed}`)),
    lead ? el("p", failed ? "lead trouble" : "lead", lead) : null, then ? el("p", "detail", then) : null,
    checks.length ? el("h3", "part measured", el("span", "", "Checks", el("span", "detail", ` ${passed} of ${checks.length} passed`)), usual) : null,
    checks.length ? gauges(checks.map(c => ({ ...c, took: seconds(c), late: isLate(c) }))) : null,
    heading("Work", `${n}, by time since handed over`),
    ...by ? grouped(of, by) : packs("checking", of, p => age(since(p.time)).replace("under ", "<")), ...nextOf(pieces)];
}
