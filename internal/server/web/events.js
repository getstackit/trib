// Lists what happened, newest first. trib says it in the same words as trib events does.
import { activity, checkText, isBad, isCheck, namesLanding, outcome, problemEvent } from "./activity.js";
import { below } from "./address.js";
import { view } from "./view.js";
import { dot, kind, line } from "./parts/line.js";
import { approvalOf, pullLink } from "./parts/pull.js";
import { around, failedRun, headlineOf, runIcon, runOf } from "./runs.js";
import { el, isWeb, length, list, plural, short } from "./words.js";

// What is here is about the search in find, and about one piece of work, commit, stage or run if
// one is picked. It is empty until the first ones are there.
let events = null, more = false, asked = 0, problem = "", complete = false;
let find = "", about = {};

// things says the same as wanted.about in live.go: what the work, commit or run was a step of.
function things(all) {
  if (about.run) return new Set(around(about.run, all).map(id => `run ${id}`));
  if (about.stage) return new Set(all.filter(e => e.stage === about.stage).flatMap(e => e.of ?? []).filter(key => key.startsWith("run ")));
  if (!about.work && !about.commit) return new Set();
  const of = new Set(all.filter(e => about.work ? e.branch === about.work : e.commit === about.commit && e.kind === "work-landed").flatMap(e => e.of ?? []));
  for (const e of all) if (e.kind === "run-started" && of.has(`run ${e.run}`)) for (const before of e.checked ?? []) of.add(`run ${before}`);
  return of;
}

// matching says the same as wanted.has there. It goes by all events that this page knows.
function matching(all) {
  const of = things(all);
  return e => ((e.of ?? []).some(thing => of.has(thing))
    || !about.run && (!about.work || e.branch === about.work) && (!about.stage || e.stage === about.stage)
      && (!about.commit || e.commit === about.commit || (e.commits ?? []).includes(about.commit)));
}
const query = before => new URLSearchParams({ find, ...about, ...(before ? { before } : {}) });

async function fetchSome(changed, before = 0) {
  const mine = ++asked;
  try {
    const reply = await fetch(below(`events.json?${query(before)}`), { signal: AbortSignal.timeout(60_000) });
    if (!reply.ok) throw new Error(`trib serve answered ${reply.status}`);
    const some = await reply.json();
    if (mine !== asked) return; // people look at something else by now
    // Some may have happened since it was asked.
    const newer = before ? events : (events ?? []).filter(e => e.n > (some.events[0]?.n ?? 0));
    events = [...newer, ...some.events];
    more = some.more;
    complete = true;
    problem = "";
  } catch (err) {
    if (mine !== asked) return;
    problem = err.message;
  }
  changed();
}

// look makes sure that there is something to show about what people picked. Until all of
// that is there, it shows what it has.
export function look(picked, changed) {
  if (asked && find === view.find && JSON.stringify(about) === JSON.stringify(picked)) return;
  find = view.find;
  about = picked;
  events = find ? null : events?.filter(matching(events)) ?? null;
  more = complete = false;
  fetchSome(changed);
}

// complete says whether all that is known about what people picked is here.
export const isComplete = () => complete;

// landingRun works out a landing run from its events, if there are any here.
export function landingRun(id) {
  const steps = events?.filter(e => e.of?.includes(`run ${id}`)) ?? [];
  return steps.length ? runOf(id, steps, events) : null;
}

// landedIn returns the first of what a run landed, to find it in the river.
export const landedIn = run => events?.find(e => e.kind === "work-landed" && e.of?.includes(run));

export const older = changed => fetchSome(changed, events.at(-1)?.n);
export const again = changed => fetchSome(changed);

// happened takes in new events, newest first. Some that are here may be among them, because
// it turned out what they are a step of.
export function happened(some, changed) {
  // The server matches field searches, both initially and when new events arrive.
  if (find && changed) return void fresh(changed);
  if (!events) return;
  const last = events[0]?.n ?? 0, again = new Map(some.map(e => [e.n, e])), matches = matching([...some, ...events]);
  events = [...some.filter(e => e.n > last && matches(e)), ...events.map(e => again.get(e.n) ?? e)];
}

// fresh looks for events that this page wasn't told about.
export async function fresh(changed) {
  if (!complete) return;
  const mine = asked;
  try {
    const reply = await fetch(below(`events.json?${query()}`), { signal: AbortSignal.timeout(60_000) });
    if (!reply.ok || mine !== asked) return;
    const some = await reply.json();
    if (mine !== asked) return;
    happened(some.events);
    changed();
  } catch { /* it is asked again soon */ }
}

export const numbered = n => events?.find(e => e.n === n);

// landing returns the commit that work landed as after an event about it. A branch can land
// more than once, so it is the first after that.
export const landing = e => e.branch && events.findLast(l => l.kind === "work-landed" && (e.landing ? l.landing === e.landing : l.branch === e.branch) && l.n >= e.n)?.commit;

const good = new Set(["work-landed", "hotfix-landed", "stage-passed", "environment-changed", "line-started", "landing-unstuck", "stage-unstuck"]);

const isGood = e => good.has(e.kind) || e.kind === "promotion-changed" && e.state === "done";
const colorOf = e => isBad(e) ? "event bad" : isGood(e) ? `event good${e.kind === "stage-passed" ? " routine" : ""}` : "event";

// What sort of thing happened. One that isn't here has a plain dot.
const signs = {
  "work-started": "branch", "work-pushed": "pushed", "work-handed-over": "queued", "work-dropped": "removed", "work-gone": "removed", "work-withdrawn": "removed", "work-checking": "started", "work-held": "held",
  "work-released": "started", "work-returned": "returned", "work-prioritized": "first", "work-landed": "merged", "run-started": "started", "run-ended": "failed", "pull-opened": "pull", "pull-reviewed": "pull", "pull-closed": "pull",
  "commit-pushed": "commit", "commit-reverted": "returned", "commits-quarantined": "aside", "commits-put-back": "merged", "quarantine-ended": "passed", "branches-deleted": "removed",
  "line-stopped": "alert", "line-started": "started", "landing-stuck": "alert", "landing-unstuck": "started", "stage-stuck": "alert", "stage-unstuck": "started", "evidence-disproved": "alert",
  "stage-checking": "started", "stage-passed": "passed", "stage-failed": "failed", "check-started": "started", "check-passed": "passed", "check-failed": "failed", "check-skipped": "passed", "check-interrupted": "returned", "check-stopped": "removed",
  "search-started": "search", "search-answered": "search", "environment-changed": "environments", "promotion-changed": "promoted", "hotfix-landed": "hotfix", "settings-skipped": "settings", "settings-known": "settings",
};
const iconOf = e => e.kind === "run-ended" ? runIcon(e.state) : signs[e.kind];

function clock(e, linked = false) {
  const at = new Date(e.time);
  const time = el("time", "time", at.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" }));
  time.dateTime = e.time;
  time.title = at.toLocaleTimeString();
  if (!linked) return time;
  const link = el("a", "time", time);
  time.className = "";
  link.title = `Event ${e.n} at ${at.toLocaleTimeString()}`;
  link.href = below(`events?find=n:${e.n}`);
  return link;
}

// said draws what happened like a line of work: what it is about, who made it, what became of
// it, and how much there is to see. If that isn't about work, the text says all.
function said(tag, e, sign, color, time, count) {
  const became = e.outcome ?? outcome(e), named = became && e.title;
  const by = [named && e.by, named && became, named && e.why, named && e.branch, count].filter(Boolean).join(" · ");
  return line(tag, { sign: sign ? kind(sign) : dot(""), title: named ? e.title : e.text, by, time, loud: Boolean(named && (color.includes("bad") || e.why || count)) }, named ? "" : "plain");
}

function jump(label, to) {
  const b = el("button", "fold", label);
  b.type = "button";
  b.dataset.key = b.dataset.show = to;
  return b;
}

function links(e, raw = false) {
  const links = [];
  if (isWeb(e.url)) {
    const a = el("a", "", e.kind.startsWith("pull-") ? "Pull request" : "Deployment");
    a.href = e.url;
    links.push(a);
  }
  for (const p of e.pulls ?? []) links.push(pullLink(p, `#${p.number}${approvalOf(p) ? ` ${approvalOf(p)}` : ""}`));
  if (e.kind === "stage-failed" && e.stage) links.push(jump("View stage", "stage " + e.stage));
  if (e.worker) links.push(jump("Worker " + e.worker.split("-").at(-1), "worker " + e.worker));
  if (raw && e.run && e.run !== about.run) links.push(jump("View run", "run " + e.run));
  if (raw && e.commit && ["work-landed", "stage-failed", "stage-passed", "commit-pushed"].includes(e.kind)) links.push(jump(short(e.commit), "commit " + e.commit));
  if (raw) {
    const a = el("a", "", "#" + e.n);
    a.href = below(`events?find=n:${e.n}`);
    links.push(a);
  }
  return links.length ? el("div", "links", links) : null;
}

const gone = (e, spot) => spot?.n === e.n && !spot.found ? el("p", "detail", "That isn’t in the river any more.") : null;

// single draws an event that stands alone. Those that are about something in the river can
// be picked, to see where that is.
function single(e, spot) {
  const place = said(e.branch || e.commit ? "button" : "div", e, iconOf(e), colorOf(e), clock(e));
  if (place.matches("button")) {
    place.type = "button";
    place.dataset.event = e.n;
    place.dataset.key = `event ${e.n}`;
    place.setAttribute("aria-pressed", String(spot?.n === e.n));
  }
  return el("li", colorOf(e), place, links(e, view.feed === "all" || find), gone(e, spot));
}

// entries puts the steps of one thing together, where its newest step is. An event can be
// a step of several.
function entries() {
  if (find || view.feed === "all") return events.filter(e => view.feed !== "problems" || problemEvent(e)).map(e => ({ steps: [e] }));
  // What a run did is beside these, so here is each step of it.
  if (about.run) {
    const checked = events.find(e => e.kind === "run-started" && e.run === about.run)?.checked ?? [];
    const of = [about.run, ...checked].map(id => `run ${id}`);
    // What it was about is said for each piece of work too, unless that was before.
    return events.filter(e => (view.feed !== "problems" || problemEvent(e)) && (e.kind !== "run-started" || e.checked) && e.of?.some(thing => of.includes(thing))).map(e => ({ steps: [e] }));
  }
  return activity(events, view.feed === "problems");
}

// standing returns the step that says how things are now. Checks only lead up to that.
function standing({ of, steps }) {
  const says = of.startsWith("landing ") ? e => e.branch && !isCheck(e) : of.startsWith("promotion ") ? e => e.kind === "promotion-changed"
    : e => !isCheck(e) && !e.kind.startsWith("search-") && e.kind !== "environment-changed";
  return steps.find(says) ?? steps[0];
}

const over = new Set(["work-landed", "run-ended", "hotfix-landed", "work-returned", "work-dropped", "work-gone", "work-withdrawn", "stage-passed", "stage-failed", "work-held", "work-handed-over"]);

// notesOf says how the checks are doing, and which ones failed even if that is over.
function notesOf(steps, now) {
  const latest = new Map(), failed = new Map(), interrupted = new Set();
  for (const e of steps.filter(isCheck)) {
    if (!latest.has(e.check)) latest.set(e.check, e.kind);
    if (e.kind === "check-interrupted") interrupted.add(e.check);
    if (e.kind === "check-failed") failed.set(e.check, (failed.get(e.check) ?? 0) + 1);
  }
  const of = (...kinds) => [...latest].filter(([, kind]) => kinds.includes(kind)).map(([name]) => name);
  const running = over.has(now.kind) || now.kind === "promotion-changed" ? [] : of("check-started"), passed = running.length ? of("check-passed", "check-skipped") : [];
  return [
    running.length || passed.length ? el("p", "detail", [running.length ? `${list(running)} running` : "", passed.length ? `${list(passed)} passed` : ""].filter(Boolean).join(", ")) : null,
    interrupted.size ? el("p", "detail", [...interrupted].map(name => name + " interrupted" +
      (["check-passed", "check-skipped"].includes(latest.get(name)) ? ", then passed" : "")).join(" · ")) : null,
    // What was handed back or failed says so itself.
    failed.size && !isBad(now) ? el("p", "detail", [...failed].map(([name, times]) =>
      `${name} failed${times > 1 ? ` ${times} times` : ""}${["check-passed", "check-skipped"].includes(latest.get(name)) ? ", then passed" : latest.get(name) === "check-started" ? ", trying again" : ""}`).join(" · ")) : null];
}

// stepText leaves out what the entry says already.
const stepText = e => isCheck(e) ? checkText(e) : e.text;

const steps = it => el("ol", "", ...it.steps.map(e => el("li", colorOf(e), el("div", "", el("span", "text", stepText(e)), clock(e, true)), links(e))));

function runLabel(run) {
  if (run.state === "failed" && run.failed.length) return list(run.failed) + " failed";
  return { running: "checking", passed: "passed", landed: "landed", interrupted: "interrupted", postponed: "waiting to retry" }[run.state];
}

// runEntry says what became of a landing run, and leads to all that it did.
function runEntry(it) {
  const run = runOf(it.of.slice(4), it.steps, events), color = failedRun(run) ? "bad" : ["landed", "passed"].includes(run.state) ? "good" : "", several = run.work.length > 1;
  const b = said("button", { text: headlineOf(run), title: several ? "" : run.work[0]?.title, by: run.work[0]?.by, outcome: runLabel(run) }, runIcon(run.state), color, clock(it.steps[0]), run.seconds > 0 ? length(run.seconds) + " run" : "");
  b.type = "button";
  b.dataset.show = it.of;
  b.dataset.key = `event ${it.of}`;
  return el("li", `event ${color}`.trim(), b, several ? el("p", "detail names", run.work.map(w => w.title).join(" · ")) : null);
}

// stepEntry is one step of the run that somebody looks at.
const stepEntry = e => isCheck(e) ? el("li", colorOf(e), said("div", { text: stepText(e) }, iconOf(e), colorOf(e), clock(e))) : single(e);

// One handover can wait, fail in a batch, then land in another run.
function requestEntry(it, spot) {
  const id = it.of.slice(8), now = it.steps.find(e => e.landing === id && namesLanding(e));
  if (it.steps.length === 1) return single(now, spot);
  const runs = [...new Set(it.steps.map(e => e.run).filter(Boolean))];
  const latest = new Map();
  for (const e of it.steps) if (isCheck(e) && !latest.has(e.check)) latest.set(e.check, e.kind);
  const passed = [...latest.values()].filter(k => ["check-passed", "check-skipped"].includes(k)).length;
  const count = [now.kind === "work-landed" && passed && plural(passed, "check") + " passed", runs.length && plural(runs.length, "run")].filter(Boolean).join(" · ");
  // A run can finish while the work still waits for its next run.
  const ended = now.kind === "work-checking" && it.steps.find(e => e.kind === "run-ended" && e.run === now.run && e.n > now.n);
  const status = ended || now;
  const summary = ended ? { ...now, outcome: runLabel({ state: ended.state, failed: ended.checks ?? [] }) || "run ended", why: ended.why } : now;
  const top = said("summary", { ...summary, branch: "" }, iconOf(status), colorOf(status), clock(it.steps[0]), count || plural(it.steps.length, "step"));
  const handover = it.steps.find(e => e.kind === "work-handed-over");
  const check = it.steps.findLast(e => e.kind === "work-checking" || e.kind === "run-started");
  const wait = (new Date(check?.time) - new Date(handover?.time)) / 1000;
  const timing = wait > 0 && check.n > handover.n ? el("p", "detail", length(wait) + " before the first run") : null;
  const actions = runs.map((run, i) => jump("Run " + (runs.length - i), "run " + run));
  if (now.kind === "work-landed" && now.commit) actions.unshift(jump("View commit", "commit " + now.commit));
  const failure = it.steps.find(e => e.kind === "check-failed");
  if (failure) {
    const a = el("a", "", "View failure");
    a.href = below(`events?find=n:${failure.n}`);
    actions.push(a);
  }
  const detail = el("details", "", top, timing, actions.length ? el("div", "links", actions) : null, steps(it));
  detail.dataset.key = "event " + it.of;
  detail.dataset.event = now.n;
  return el("li", colorOf(status), detail, ...notesOf(it.steps, status), gone(now, spot));
}

function cleanupEntry(it) {
  const removed = it.steps.filter(e => e.kind === "branches-deleted");
  const names = removed.flatMap(e => (e.branches ?? []).map((branch, i) => ({ ...e, text: [branch, e.commits?.[i]?.slice(0, 8)].filter(Boolean).join(" · ") })));
  if (!names.length) return single(it.steps[0]);
  const text = names.length === 1 ? "Deleted 1 landed branch" : `Deleted ${names.length} landed branches`;
  const detail = el("details", "", said("summary", { text }, "removed", "", clock(it.steps[0])), steps({ steps: names }));
  detail.dataset.key = "event " + it.of;
  return el("li", "event routine", detail);
}

// entry draws something with its steps, which are there when people open it.
function entry(it, spot) {
  if (it.of?.startsWith("run ")) return runEntry(it);
  if (it.of?.startsWith("request ")) return requestEntry(it, spot);
  if (it.of?.startsWith("cleanup ")) return cleanupEntry(it);
  if (about.run && !find && view.feed !== "all") return stepEntry(it.steps[0]);
  if (it.steps.length === 1) return single(it.steps[0], spot);
  const now = standing(it), d = el("details", "", said("summary", now, iconOf(now), colorOf(now), clock(it.steps[0]), `${it.steps.length} steps`), steps(it));
  d.dataset.key = `event ${it.of}`;
  d.dataset.event = now.n;
  return el("li", colorOf(now), d, links(now), ...notesOf(it.steps, now), gone(now, spot));
}

function button(label, act) {
  const b = el("button", "fold", label);
  b.type = "button";
  b.dataset.key = b.dataset.events = act;
  return b;
}

// draw lists them. Spot has the number of the one that was picked, and whether what it is
// about was found in the river.
export function draw(spot) {
  if (!events) return [problem ? el("p", "none", `Can’t get the events: ${problem} `, button("Try again", "again")) : el("p", "none", "Loading")];
  if (!events.length) return [el("p", "none", !complete ? "Loading" : find ? "Nothing that happened has those words."
    : Object.keys(about).length ? "Nothing has been written down about this." : "Nothing has been written down yet. trib watch does that.")];
  const days = [];
  for (const it of entries()) {
    const day = new Date(it.steps[0].time).toDateString();
    if (days.at(-1)?.day !== day) days.push({ day, lines: [] });
    days.at(-1).lines.push(entry(it, spot));
  }
  const name = day => day === new Date().toDateString() ? "Today"
    : new Date(day).toLocaleDateString([], { weekday: "long", day: "numeric", month: "long" });
  return [!days.length ? el("p", "none", "No problems in these events.") : null, ...days.flatMap(d => [el("h3", "part", name(d.day)), el("ul", "events", ...d.lines)]),
    problem ? el("p", "none", `Can’t get more: ${problem}`) : null,
    more ? button("Show older", "older") : null];
}
