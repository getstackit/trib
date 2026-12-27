// Build activity from the history loaded so far, newest first. Each handover has
// its own ID. Shared checks belong to every landing that was in that run.
import { length, list, pieceIs, short } from "./words.js";

export const isCheck = e => e.kind.startsWith("check-");
const failed = new Set(["work-returned", "check-failed", "stage-failed", "stage-stuck", "landing-stuck", "line-stopped", "commit-reverted", "commits-quarantined", "evidence-disproved"]);
export const isBad = e => failed.has(e.kind) || e.kind === "run-ended" && ["failed", "split", "stopped"].includes(e.state)
  || e.kind === "promotion-changed" && ["failed", "refused"].includes(e.state);
const attention = new Set(["work-held", "check-interrupted", "line-started", "landing-unstuck", "stage-unstuck", "settings-skipped", "settings-known", "queue-paused", "queue-resumed", "quarantine-ended", "commits-put-back"]);
export const problemEvent = e => isBad(e) || attention.has(e.kind) || e.kind === "run-ended" && ["postponed", "interrupted"].includes(e.state);

// Use the event fields directly. Text remains the fallback for unknown events.
export function outcome(e) {
  switch (e.kind) {
    case "work-started": return "started";
    case "work-pushed": return "pushed";
    case "work-handed-over": return "handed over";
    case "work-held": return pieceIs(e.state === "aside" ? "aside" : "held");
    case "work-checking": return "checking";
    case "work-released": return pieceIs("ready") + " again";
    case "work-returned": return pieceIs("back");
    case "work-dropped": return "dropped";
    case "work-prioritized": return "put first";
    case "hotfix-landed": return `hotfix for ${e.stage} landed${e.checks?.length ? ", skipped " + list(e.checks) : ""}`;
    case "work-landed": return [e.commit ? `landed as ${short(e.commit)}` : "landed", e.seconds && `${length(e.seconds)} total`].filter(Boolean).join(" · ");
    default: return "";
  }
}

export function checkText(e) {
  const how = { "check-started": "started", "check-skipped": e.evidence ? `skipped, evidence in ${short(e.evidence)}` : "passed before",
    "check-passed": "passed", "check-failed": "failed", "check-stopped": "stopped", "check-interrupted": "interrupted" }[e.kind];
  if (!how || !e.check) return e.text;
  const names = e.tests?.length ? list(e.tests) : e.muted?.length ? `muted failures in ${list(e.muted)}` : "";
  return [`${e.check} ${how}`, e.try > 1 && `try ${e.try}`, e.seconds && length(e.seconds), names, e.why].filter(Boolean).join(" · ");
}

export const namesLanding = e => e.landing && (e.kind.startsWith("work-") || e.kind === "hotfix-landed");

export function activity(events, problems = false) {
  // A page can cut through a batch. Only build a landing row for work
  // we can name. Otherwise the same run would appear once per missing row.
  const named = new Set(events.filter(namesLanding).map(e => e.landing));
  const runs = new Map(), cleaned = new Set(), landed = new Set(), groups = new Map();
  for (const e of events) {
    if (e.kind === "branches-deleted") for (const name of e.branches ?? []) cleaned.add(name + new Date(e.time).toDateString());
    if (e.kind === "work-landed") landed.add(e.branch + " " + e.time);
    if (!e.run) continue;
    if (!runs.has(e.run)) runs.set(e.run, new Set());
    for (const id of e.landings ?? []) if (named.has(id)) runs.get(e.run).add(id);
    if (named.has(e.landing)) runs.get(e.run).add(e.landing);
  }
  function add(key, e) {
    if (!groups.has(key)) groups.set(key, { of: key, steps: [] });
    groups.get(key).steps.push(e);
  }
  // Older logs can lack landing IDs. Keep folding a successful earlier run
  // into the run that used its checks.
  const checked = new Map();
  for (const e of events) for (const id of e.checked ?? []) checked.set(id, e.run);
  for (const e of events) {
    // Older watchers saw the removal of an announcement as a drop after landing.
    if (e.kind === "work-dropped" && !e.landing && landed.has(e.branch + " " + e.time)) continue;
    if (e.kind === "branches-deleted" || e.kind === "work-gone" && e.reason === "branch-deleted" && !e.landing && cleaned.has(e.branch + new Date(e.time).toDateString())) {
      add("cleanup " + new Date(e.time).toDateString(), e);
      continue;
    }
    const run = e.run ?? e.of?.find(k => k.startsWith("run "))?.slice(4);
    const ids = runs.get(run)?.size ? runs.get(run) : runs.get(checked.get(run));
    if (namesLanding(e)) add("request " + e.landing, e);
    else if (ids?.size) for (const id of ids) add("request " + id, e);
    else if (checked.has(run)) continue;
    else if (run) add("run " + run, e);
    else if (e.of?.length) for (const key of e.of) add(key, e);
    else add("event " + e.n, e);
  }
  return [...groups.values()].filter(it => !problems || it.steps.some(problemEvent));
}
