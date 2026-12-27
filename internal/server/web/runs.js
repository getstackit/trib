// Works out what a landing run did from its events, newest first. A run is one go at landing
// some work: it goes on top of the branch, is checked once, and then it lands or it doesn't.
import { clock, length, list, pieceIs } from "./words.js";

export const runIcon = state => ({ landed: "merged", passed: "passed", interrupted: "returned", postponed: "held", running: "started" })[state] ?? "failed";

const ends = { "hotfix-landed": "landed", "work-landed": "landed", "work-returned": "returned", "work-held": "held" };

// around says the same as in groups.go: a run, those that checked its work, the one it was split from, and those that what
// it left undone was tried in next. It takes all events, newest first.
export function around(id, all) {
  const found = new Set([id]), left = new Set();
  for (const e of all.toReversed()) {
    if (e.run === id && e.branch) left[["work-landed", "hotfix-landed", "work-returned"].includes(e.kind) ? "delete" : "add"](e.branch);
    else if (e.run && left.delete(e.branch)) found.add(e.run);
    if (e.run === id) for (const before of [e.from, ...e.checked ?? []]) if (before) found.add(before);
    if (e.from === id) found.add(e.run);
  }
  return [...found];
}

// interrupt notes that a check had to stop and starts again, which is at a time that comes later.
function interrupt(c, what) {
  c.again = [...c.again ?? [], what];
  Object.assign(c, { state: "waiting", started: undefined });
}

// againOf says that a check started again and why, for one of those times.
export function againOf({ at, seconds, why }) {
  return `${at ? `Started again at ${clock(at)}` : "Waits to start again"}, after ${length(seconds ?? 0)}${why ? `: ${why}` : ""}`;
}

// checkedIn fills in how the checks went for work that passed in other runs before it landed.
// Several of those can have run the same check at the same time, and then the longest counts.
function checkedIn(runs, checks) {
  for (const c of runs.flatMap(r => r.checks)) {
    const now = checks.get(c.name), kept = !now || now.reused || now.evidence;
    if (c.state === "passed" && c.seconds && (kept || now.earlier && now.seconds < c.seconds)) checks.set(c.name, { ...c, earlier: true });
  }
}

// runOf also looks at other events, to find what became of the work that it left undone.
export function runOf(id, steps, all = steps) {
  const inOrder = steps.toReversed(), end = inOrder.find(e => e.kind === "run-ended"), first = inOrder.find(e => e.run === id) ?? inOrder[0];
  const work = new Map(), checks = new Map();
  for (const e of inOrder) {
    if (e.kind.startsWith("check-")) {
      const c = checks.get(e.check) ?? { name: e.check, state: "running", failed: 0 };
      checks.set(e.check, c);
      if (e.kind === "check-started") {
        // Versions of trib before check-interrupted only said that it started once more.
        if (c.state === "running" && c.started) interrupt(c, { seconds: (new Date(e.time) - new Date(c.started)) / 1000 });
        const last = c.again?.at(-1);
        if (last && !last.at) last.at = e.time;
        Object.assign(c, { state: "running", started: e.time, reused: false, stopped: undefined });
      } else if (e.kind === "check-interrupted") interrupt(c, { seconds: e.seconds, why: e.why, worker: e.worker });
      else if (e.kind === "check-stopped") Object.assign(c, { state: "waiting", started: undefined, stopped: { seconds: e.seconds, why: e.why } });
      else if (e.kind === "check-skipped") {
        // Without evidence it passed on the same files before, maybe in this run.
        if (!e.evidence) Object.assign(c, c.state === "passed" ? {} : { state: "passed", reused: true, seconds: undefined });
        // The stage says this once more about the commit that lands.
        else if (c.state === "running" && !c.started) Object.assign(c, { state: "passed", evidence: e.evidence, own: e.evidence === e.commit });
      } else {
        Object.assign(c, { state: e.kind.slice(6), seconds: e.seconds });
        if (c.state === "failed") c.failed++;
      }
      continue;
    }
    if (e.kind === "run-started") {
      for (const branch of e.branches ?? []) if (!work.has(branch)) work.set(branch, { branch, title: branch });
    }
    if (!e.branch) continue;
    const w = work.get(e.branch) ?? { branch: e.branch };
    work.set(e.branch, Object.assign(w, { title: e.title || w.title || e.branch, by: e.by || w.by }));
    if (ends[e.kind] && e.run === id) Object.assign(w, { how: ends[e.kind], commit: e.commit, why: e.why, waited: e.kind === "work-landed" ? e.seconds : undefined });
  }
  const checked = steps.find(e => e.kind === "run-started" && e.run === id)?.checked ?? [];
  const before = checked.map(other => runOf(other, all.filter(e => e.run === other), all)).filter(r => r.last);
  checkedIn(before, checks);
  const landed = [...work.values()].filter(w => w.how === "landed").length;
  let state = landed ? "landed" : end?.state ?? "running";
  const from = steps.find(e => e.from)?.from, into = around(id, all).filter(other => other !== id && other !== from && !checked.includes(other));
  if (state === "running" && into.length) state = "interrupted"; // trib was stopped before it could say so
  for (const w of work.values()) w.again = !w.how && all.some(e => e.branch === w.branch && into.includes(e.run));
  const last = inOrder.findLast(e => e.run === id) ?? inOrder.at(-1);
  const began = [first?.time, ...before.map(r => r.began)].filter(Boolean).sort()[0];
  // Checks that didn't get to an answer were still running when it ended.
  if (state !== "running") for (const c of checks.values()) if (c.state === "running") c.state = "waiting";
  return { id, state, from, into, checked, work: [...work.values()], checks: [...checks.values()], base: steps.findLast(e => e.base)?.base,
    failed: end?.checks ?? [], why: end?.why, began, seconds: state === "running" ? null : (new Date(last.time) - new Date(began)) / 1000, last };
}

export const failedRun = run => ["split", "failed", "stopped"].includes(run.state);

// headlineOf says in one line what became of it.
export function headlineOf(run) {
  const n = run.work.length, one = run.work[0]?.title ?? "Nothing", them = n === 1 ? one : `${n} together`;
  if (!n) return "Landing run";
  const failed = run.failed.length ? `failed ${list(run.failed)}` : "couldn’t land";
  switch (run.state) {
    case "landed": {
      const landed = run.work.filter(w => w.how === "landed"), rest = n - landed.length;
      return `Landed ${landed.length === 1 ? landed[0].title : `${landed.length} together`}${rest ? `, ${rest} didn’t` : ""}`;
    }
    case "running": return `Checking ${them}`;
    case "passed": return run.into.length ? `${them} passed` : `${them} passed, to land next`;
    case "split": return `${them} ${failed}, so trib tried fewer`;
    case "failed": return `${them}: ${run.failed.length ? `${list(run.failed)} failed` : "couldn’t land"}`;
    case "stopped": return `${them} ${failed}, and so does the branch by itself`;
    case "interrupted": return `${them}: interrupted`;
    default: return `${them}: has to be tried again`;
  }
}

// outcomeOf says what became of one piece of its work.
export function outcomeOf(w, run) {
  if (w.how === "landed") return w.waited ? `landed ${length(w.waited)} after it was handed over` : "landed";
  if (w.how === "returned") return pieceIs("back");
  if (w.how === "held") return pieceIs("held");
  if (run.state === "running") return "";
  if (run.state === "passed") return "passed";
  return w.again ? "tried again" : "went back in the queue";
}

export function noteOf(c) {
  if (c.reused) return c.failed ? "failed, but had passed before" : "had passed already";
  if (c.evidence) return c.own ? "had passed already" : `skipped, evidence in ${c.evidence.slice(0, 8)}`;
  if (c.stopped) return `stopped after ${length(c.stopped.seconds ?? 0)}${c.stopped.why ? `: ${c.stopped.why}` : ""}`;
  if (c.state === "waiting") return "not finished";
  const took = c.seconds ? `${c.state} in ${length(c.seconds)}` : c.state;
  return c.state === "passed" && c.failed ? `failed, then ${took}` : c.state === "running" && c.failed ? "failed, trying again" : took;
}

// aside returns what a text says about something besides its title and branch, or "" if it
// doesn't name it.
export function aside(text, title, branch = "") {
  const at = text.indexOf(title);
  if (at < 0) return "";
  const before = text.slice(0, at).replace(/:?\s*$/, "").toLowerCase();
  const after = text.slice(at + title.length).replace(branch ? ` (${branch})` : "", "").replace(/^[:,]?\s+/, "");
  return [before, after].filter(Boolean).join(after.startsWith("as ") ? " " : ": ");
}
