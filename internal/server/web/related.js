// Finds the events that belong to what people picked: a piece of work, a commit, a stage or a run.
// trib serve does the same in live.go and groups.go, for events that the page doesn't have. Both
// are tested with the cases in related.cases.mjs.

// around returns a run, those that checked its work, the one it was split from, and those that what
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

// things returns what the work, commit or run was a step of.
function things(about, all) {
  if (about.run) return new Set(around(about.run, all).map(id => `run ${id}`));
  if (about.stage) return new Set(all.filter(e => e.stage === about.stage).flatMap(e => e.of ?? []).filter(key => key.startsWith("run ")));
  if (!about.work && !about.commit) return new Set();
  const of = new Set(all.filter(e => (!about.work || e.branch === about.work) && (!about.commit || e.commit === about.commit && e.kind === "work-landed")).flatMap(e => e.of ?? []));
  for (const e of all) if (e.kind === "run-started" && of.has(`run ${e.run}`)) for (const before of e.checked ?? []) of.add(`run ${before}`);
  return of;
}

// matching tells which events are about something. It goes by all events that this page knows.
export function matching(about, all) {
  const of = things(about, all);
  return e => ((e.of ?? []).some(thing => of.has(thing))
    || !about.run && (!about.work || e.branch === about.work) && (!about.stage || e.stage === about.stage)
      && (!about.commit || e.commit === about.commit || (e.commits ?? []).includes(about.commit)));
}
