// Says which stages are under way, so that log.js and flow.js can draw a line for each beside
// the branch, from the commit that it has passed to the one that it is on its way to.
import { baseOf } from "./hotfixes.js";
import { underWay } from "./deployment.js";
import { failing, gateOf } from "./rows.js";
import { length, list, placeName, plural, since } from "./words.js";

const median = of => of.length ? of.sort((a, b) => a - b)[of.length >> 1] : 0;
const lasting = (began, usual) => `for ${length(since(began))}${usual ? `, usually ${length(usual)}` : ""}`;

// lanesOf lists them. From and to are places in data.commits, and from is missing if nothing
// has passed yet. How is one of:
//   moving   it is being checked or deployed now
//   waiting  it will be, but something else goes first
//   failed   it didn't get there
//   lost     nobody can say whether it will
//   triage   it failed, and trib is testing the commits on the way to find which one broke it
// Trib goes on with newer commits while it looks, so a stage can have a line for each.
export function lanesOf(data) {
  const gate = gateOf(data);
  return data.stages.flatMap((stage, level) => {
    const s = stage.name === gate?.name ? gate : stage, e = s.environment, way = wayOf(data, s), triage = triageOf(data, s);
    const to = way ? data.commits.findIndex(c => c.sha === way.sha) : -1, lanes = [], is = { name: s.name, level, gate: s === gate };
    const same = triage && way?.how === "failed" && to === triage.to && s !== gate;
    if (to >= 0 && way.from !== to) lanes.push({ ...is, key: `next ${s.name}`, here: e?.running === way.sha, ...way, ...same ? { how: "triage", triage } : {}, to, note: `${s.name}: ${way.note}` });
    if (triage && !same) lanes.push({ ...is, key: `triage ${s.name}`, how: "triage", triage, from: triage.from, to: triage.to, note: `${s.name}: ${triaging(s)}` });
    return lanes;
  });
}

const open = s => (s.searches ?? []).filter(q => !q.answer);
const triaging = s => `${placeName("recovery")} ${plural(Math.max(...open(s).map(q => q.among)))}`;

// triageOf says which commits trib is looking through for what broke a stage, as places in
// data.commits: from is the last that passed, and to the one that failed. Left are those that
// can still be it, and trying the one that is being tested. An older trib watch only says how
// many there are, so then all of them are left.
export function triageOf(data, s) {
  const q = open(s).sort((a, b) => b.among - a.among)[0];
  if (!q || !s.tagged) return null;
  const to = s.behind - q.among, at = sha => data.commits.findIndex(c => c.sha === sha);
  if (to < 0) return null;
  const all = Array.from({ length: q.among }, (_, i) => to + i);
  return { from: s.behind, to, all, left: q.left ? q.left.map(at).filter(i => i >= 0) : all, trying: q.trying ? at(q.trying) : -1 };
}

function wayOf(data, s) {
  const e = s.environment, p = e && underWay(data, s);
  if (p && p.commit !== e.running) {
    const usual = median((e.promotions ?? []).filter(o => o.state === "done" && o.accepted && o.ended).map(o => (new Date(o.ended) - new Date(o.accepted)) / 1000));
    return { sha: p.commit, from: e.running ? baseOf(data, s) : undefined, how: p.started ? "moving" : "waiting", deploys: true, note: p.started ? `deploying ${lasting(p.accepted ?? p.time, usual)}` : "waiting to be deployed" };
  }
  if (!s.target) return null;
  const way = (how, note) => ({ sha: s.target, from: s.tagged ? s.behind : undefined, how, note });
  switch (s.state) {
  case "failed": return way("failed", `${list(failing(s).filter(c => c !== s.name))} failed`.trim() + `${open(s).length ? `, ${triaging(s)}` : ""}`);
  case "stuck": return way("lost", "can’t be checked");
  case "quiet": return way("lost", "gone quiet");
  case "checking": {
    const running = s.checks.filter(c => c.state === "running" && c.started);
    if (!running.length) return s.checks.some(c => c.state === "waiting") ? way("waiting", "waiting its turn") : way("moving", "about to pass");
    // They run side by side, so the slowest one counts.
    const usual = Math.max(...running.map(c => median((s.timings ?? []).flatMap(t => t.checks).filter(o => o.name === c.name && o.state === "passed" && o.seconds).map(o => o.seconds))));
    return way("moving", `checking ${lasting(running.map(c => c.started).sort()[0], usual)}`);
  }
  }
  return null;
}
