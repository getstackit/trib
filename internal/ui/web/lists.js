// Lists the work in a stretch of the river, or what a search finds.
import { checksOf, checksText } from "./parts/checks.js";
import { commit, opens } from "./parts/commit.js";
import { icon } from "./parts/icon.js";
import { dot, line } from "./parts/line.js";
import { pullsShort } from "./parts/pull.js";
import { view } from "./view.js";
import { closedOf, holder, linkOf, others, sizeOf, standing } from "./work.js";
import { age, clock, el, isWeb, length, placeName, personOf, pieceIs, plural, short, since } from "./words.js";

// A list shows this many at first.
const atFirst = 12;

// more hides something until people ask for it. Its key keeps it open from then on. The label is
// a text or a line.
export function more(key, label, ...content) {
  const d = el("details", "", typeof label === "string" ? el("summary", "", label) : label, ...content);
  d.dataset.key = key;
  return d;
}

// releasesButton opens what went to a stage's environment so far.
export const releasesButton = stage => leadsTo("releases", stage, "Release history");

// rollbackButton opens what ran there before, to go back to.
export const rollbackButton = (stage, label = "Roll back") => leadsTo("rollback", stage, label);

function leadsTo(view, stage, label) {
  const b = el("button", "fold", label);
  b.type = "button";
  b.dataset.show = `${view} ${stage}`;
  b.dataset.key = `${view} of ${stage}`;
  return b;
}

// linked draws a pull request. Its address comes from an adapter, so it has to be a web one.
export function linked(l) {
  if (!l) return null;
  return el("p", "detail", nameOf(l), ` ${l.note}`);
}

function nameOf(l) {
  const name = el(isWeb(l.url) ? "a" : "span", "", l.text);
  if (name.matches("a")) {
    name.href = l.url;
    name.append(" ", icon("leaves"));
  }
  return name;
}

// apart says that no piece of a stack was handed over or is up for review, so there is nothing
// to say about each.
const apart = group => group.every(p => p.state === "draft" && !p.pull);

// brief is what a line says beside the title. Of a step it leaves out what its section says.
function brief(p, step) {
  if (p.madeWay || p.putFirst) return [p.mends, p.madeWay || p.putFirst, p.madeWay ? "" : p.trouble].filter(Boolean).join(" · ");
  if (p.mends) return [p.mends, p.trouble || p.why || (p.state === "draft" ? p.commits ? plural(p.commits) : "no commits yet" : "")].filter(Boolean).join(" · ");
  if (p.state === "aside") return p.tries ? `${p.trouble}, so other work goes first` : `finding out why ${p.trouble}`;
  if (p.state === "checking" && p.trouble) return p.trouble;
  if (p.restack) return "needs restacking";
  if (p.group && !p.trouble && !apart(p.group)) return [p.pull ? `#${p.pull.number}` : "", step && standing(p) === pieceIs(p.state) ? "" : standing(p)].filter(Boolean).join(" · ");
  if (p.blockedBy) return `waits for ${p.blockedBy}`;
  if (p.why) return p.state === "held" && p.below ? `waits for ${p.below.pull ? `#${p.below.pull.number}` : `“${p.below.title}”`}` : p.why;
  if (p.stack) return `#${p.pull.number} · ${approvalOf(p.stack)}`;
  if (p.pull) return `#${p.pull.number}${p.state === "closed" ? ` ${p.pull.state}` : ""}`;
  if (p.state === "draft") return `${p.commits ? plural(p.commits) : "no commits yet"}${p.on && !p.group ? ", stacked" : ""}`;
  return "";
}

// runLink opens a landing run among the events. Older versions of trib don't say which it was.
export function runLink(run, from) {
  const b = el("button", "fold", "View run");
  b.type = "button";
  b.dataset.show = `run ${run}`;
  b.dataset.key = `run ${run} of ${from}`;
  return b;
}

function progress(p) {
  if (p.state === "closed") return p.handed ? "handed over, but doesn’t land" : "its branch is still there";
  if (p.handed) return { back: `${pieceIs("back")} ${age(since(p.at))} ago`, held: `${pieceIs("held")} for ${age(since(p.at))}`, aside: `${p.tries ? pieceIs("aside") : "failed"} ${age(since(p.at))} ago`, checking: `${pieceIs("checking")} for ${length(Math.max(1, Math.floor(since(p.at))))}`,
    review: "lands once it is approved" }[p.state] ?? `waiting for ${age(since(p.at))}`;
  return [p.started ? `started ${age(since(p.started))} ago` : "", p.commits ? plural(p.commits) : "no commits yet",
    p.quiet || p.dormant ? `no activity for ${age(since(p.at))}` : p.commits || !p.started ? `last active ${age(since(p.at))} ago` : ""].filter(Boolean).join(" · ");
}

export const folderName = f => f === "." ? "top of the repository" : `${f}/`;

const approvalOf = stack => ({
  pending: "awaiting approval", consolidated: "approved together", individual: "approved individually",
})[stack.approval];

export const sessionName = a => a.session ? `${a.name} · ${a.session}` : `${a.name} (session unknown)`;

// codeOf opens what a piece of work changes, without what it builds on. Work that was only
// announced has nothing yet, and the branch of closed work can be gone.
const codeOf = p => !p.sha || p.commits === 0 || p.state === "closed" ? null : opens(p.below ? `${p.on}..${p.name}` : p.name);

// The owner can be someone other than the author. Availability comes
// from the same snapshot as the claim, independent of the browser clock.
function repairOf(p) {
  if (p.state !== "back" || !p.repair) return "";
  const { available, owner, until } = p.repair;
  if (available) return until ? "claim expired, available to fix" : "available to fix";
  return `repair reserved for ${owner} until ${clock(until)}`;
}

// work draws a piece of work. As a step of a stack it has its number for a sign and says at the end
// where it is, and its key is another one if it is listed as work elsewhere. A bare one leaves out
// its checks, for a list that says how they are doing.
export function work(p, { step, end, elsewhere, holds, by, bare } = {}) {
  const track = el("button", "fold", view.track === p.name ? "Stop following" : "Follow branch");
  track.type = "button";
  track.dataset.track = p.name;
  track.dataset.key = `track ${p.name}`;
  const repair = repairOf(p), summary = step ? p.trouble || "" : [p.author, by, brief(p, by)].filter(Boolean).join(" · ");
  const d = more(`${elsewhere ? "step" : "piece"} ${p.name}`, line("summary", {
    sign: step ? el("span", "step", `${step}`) : dot(`${p.state}${p.dormant ? " dormant" : ""}${p.trouble ? " trouble" : ""}`), title: p.title,
    by: repair ? [summary, el("span", "detail", summary ? " · " : "", repair)] : summary,
    time: end ?? age(since(p.at)).replace("under ", "<"), loud: Boolean(p.trouble || p.mends || p.first || step || repair) }),
    el("p", "detail", ...p.url ? [commit(p.sha, p.url), " · "] : [], `${p.name} · ${p.author} · ${progress(p)}`),
    p.person && p.person !== p.author ? el("p", "detail", `For ${p.person}`) : null,
    ...(p.agents ?? []).map(a => el("p", "detail", sessionName(a))),
    p.first?.why ? el("p", "why", `Put first: ${p.first.why}`) : null,
    p.folders?.length ? el("p", "detail", `changes ${p.lines ? `${plural(p.lines, "line")} in ` : ""}${p.folders.map(folderName).join(", ")}`) : null,
    bare ? null : p.running?.length ? checksOf(p.running) : p.ring ? el("p", "detail", checksText(p)) : null,
    p.run ? runLink(p.run, p.name) : null,
    codeOf(p),
    p.evidence ? el("p", "detail", "Evidence for this tip · ", p.passed.map(name => `${name} @ ${short(p.evidence[name])}`).join(", ")) : null,
    p.unproven?.length ? el("p", "detail", `No matching evidence · ${p.unproven.join(", ")}`) : null,
    p.on ? el("p", "detail", `Builds on ${p.on}${p.onSource ? ` (${p.onSource})` : ""}`) : null,
    p.above.length ? el("p", "detail", `${p.above.length} more ${p.above.length > 1 ? "build" : "builds"} on it`) : null,
    p.stack ? linked({ ...linkOf(p.pull), note: approvalOf(p.stack) }) : linked(linkOf(p.pull)), p.state === "closed" ? null : track,
    p.risk ? el("p", "detail", `Risk: ${[p.risk.level, p.risk.reason, p.risk.checks?.length ? `also has to pass ${p.risk.checks.join(", ")}` : "", p.risk.alone ? "tested by itself" : ""].filter(Boolean).join(" · ")}`) : null,
    p.why ? el("p", "why", p.why) : null,
    p.next ? el("p", "detail", p.next) : null,
    p.output ? more(`output ${p.name}`, "Output", el("pre", "", p.output)) : null);
  d.firstElementChild.dataset.work = p.name;
  d.className = `piece${p.trouble ? " bad" : `${p.mends ? " hotfix" : ""}${p.first ? " first" : ""}`}${view.me && personOf(p) === view.me ? " mine" : ""}${elsewhere && !holds ? " later" : ""}`;
  return d;
}

const placeOf = p => p.ahead ? placeName("ahead") : p.among ? placeName("recovery") : pieceIs(p.state);

// elsewhere says where the rest of a stack is.
export function elsewhere(rest) {
  const n = sizeOf(rest), counts = countsOf(rest);
  return `${n} more of this stack${counts.includes(",") ? `: ${counts}` : ` ${n > 1 ? "are" : "is"} ${placeOf(rest[0])}`}`;
}

// countsOf says how many of these are where.
function countsOf(pieces) {
  const counts = new Map();
  for (const p of pieces) counts.set(placeOf(p), (counts.get(placeOf(p)) ?? 0) + sizeOf([p]));
  return [...counts].map(([where, m]) => `${m} ${where}`).join(", ");
}

// A longer stack folds up what of it is in other stretches.
const longStack = 8;

// furthest is the piece of a stack that is the closest to landing.
const far = ["checking", "ready", "aside", "review", "held", "back", "draft"];
const furthest = group => group.reduce((a, b) => far.indexOf(b.state) < far.indexOf(a.state) ? b : a);

// stack draws the work that builds on each other. The whole stack is where the first of it is,
// with counts by state and every step from its base up. Everywhere else are
// only the pieces that are there, since each says which step it is.
function stack(key, group, here) {
  const n = sizeOf(group), first = furthest(group);
  if (!here.includes(first)) return el("section", "", ...here.map(p => work(p, { by: `step ${stepOf(p)} of ${n}` })));
  const held = holder(group)?.piece, rest = group.filter(p => !here.includes(p)), folds = n > longStack && rest.length;
  const draw = p => [...others(p).map(m => member(p, m)), work(p, { step: stepOf(p) + others(p).length, end: whereIs(p, p === held), elsewhere: !here.includes(p), holds: p === held })];
  return el("section", "stack", line("div", { sign: dot(first.state), title: `Stack of ${n}`, by: [...new Set(group.map(p => p.author)), apart(group) ? "not handed over" : "", countsOf(group)].filter(Boolean).join(" · "), loud: true }),
    ...group.filter(p => !folds || here.includes(p)).flatMap(draw), folds ? more(`stack ${key} ${group[0].name}`, elsewhere(rest), ...rest.flatMap(draw)) : null);
}

// stepOf is which step of its stack this is, counted from the base.
const stepOf = p => p.group ? sizeOf(p.group.slice(0, p.group.indexOf(p))) + 1 : 1;

// whereIs says at the end of a step where that is. The one that everything waits for has a link
// if a person can approve it.
function whereIs(p, holds) {
  if (!holds || p.state !== "review" || !isWeb(p.pull?.url)) return el("span", "time", p.state === "draft" && p.pull ? "a draft" : placeOf(p) ?? standing(p));
  const a = el("a", "time", `approve #${p.pull.number}`);
  a.href = p.pull.url;
  return a;
}

// member draws a pull request that lands as a part of other work.
function member(p, m) {
  const note = m.approved ? "approved" : p.stack.approval === "pending" ? "to approve" : "covered by the stack’s approval";
  return line("div", { sign: dot(p.state), title: m.title || m.branch, by: [nameOf({ text: `#${m.pr}`, url: m.url }), ` · ${note}`] }, "piece member");
}

// packs lists this work with one line for each stack, which opens to its steps. At the end of each
// is what ends says of it.
export function packs(key, pieces, ends) {
  const listed = [], seen = new Set();
  for (const p of pieces) {
    if (seen.has(p)) continue;
    const group = p.group ?? [p], here = group.filter(o => pieces.includes(o)), rest = group.filter(o => !pieces.includes(o)), n = sizeOf(group);
    for (const o of here) seen.add(o);
    const end = o => el("span", "time", ends(o));
    if (sizeOf(here) === 1) {
      listed.push([work(p, { by: n > 1 ? `step ${stepOf(p)} of ${n}` : "", end: end(p), bare: true }), 1]);
      continue;
    }
    const steps = here.flatMap(o => [...others(o).map(m => member(o, m)), work(o, { step: stepOf(o) + others(o).length, end: end(o), bare: true })]);
    const names = [...new Set(here.map(o => o.author))].join(", "), failed = here.find(o => o.trouble);
    listed.push([more(`pack ${p.name}`, line("summary", { sign: dot(failed ? "checking trouble" : "checking"), title: p.title,
      by: [names, rest.length ? `${sizeOf(here)} of a stack of ${n}` : `stack of ${n}`].join(" · "), end: end(p) }), ...steps, rest.length ? el("p", "detail", elsewhere(rest)) : null), sizeOf(here)]);
  }
  const later = listed.slice(atFirst), left = later.reduce((n, [, size]) => n + size, 0);
  return [...listed.slice(0, atFirst).map(([part]) => part), later.length ? more(`rest ${key}`, `Show ${left} more`, ...later.map(([part]) => part)) : null];
}

// lines lists exactly these pieces, and those of one stack together.
export function lines(key, pieces, first = atFirst) {
  const remaining = new Set(pieces);
  function take(limit) {
    const parts = [];
    let shown = 0;
    for (const p of remaining) {
      if (shown >= limit) break;
      const group = p.group ?? [p], here = group.filter(o => remaining.has(o));
      for (const o of here) remaining.delete(o);
      parts.push(p.group || p.stack ? stack(key, group, here) : work(p));
      shown += here.length;
    }
    return parts;
  }
  const parts = take(first), left = remaining.size;
  if (left) {
    // A link or a river dot can pick a piece before its parent is open.
    const rest = `rest ${key}`;
    const needed = view.open.has(rest) || pieces.some(p => remaining.has(p) && view.open.has(`piece ${p.name}`));
    parts.push(more(rest, `Show ${left} more`, ...needed ? take(left) : []));
  }
  return parts;
}

export const heading = (text, note) => el("h3", "part", text, note ? el("span", "detail", ` ${note}`) : null);
export const none = text => el("p", "none", text);

function groupNames(p, by) {
  if (by === "folder") return p.folders?.length ? p.folders : [""];
  if (by === "session") return p.agents?.length ? p.agents.map(sessionName) : ["No agent recorded"];
  return [personOf(p) || "Unknown person"];
}

// Count a piece once in each folder or session it belongs to.
export function groupsOf(pieces, by) {
  const groups = new Map();
  for (const p of pieces) for (const name of new Set(groupNames(p, by))) {
    if (!groups.has(name)) groups.set(name, []);
    groups.get(name).push(p);
  }
  return [...groups].sort((a, b) => b[1].length - a[1].length || a[0].localeCompare(b[0]));
}

export function grouped(pieces, by) {
  return groupsOf(pieces, by).map(([name, of]) => {
    const label = by === "folder" ? name ? folderName(name) : "no files yet" : name;
    return more(`${by} ${name}`, `${label} · ${plural(of.length, "piece")}`, ...of.map(p => work(p)));
  });
}

// Pieces are replaced with each snapshot. Reuse their search text across
// keystrokes and between the river and the list without retaining old work.
const indexed = new WeakMap();
function searchText(p) {
  if (indexed.has(p)) return indexed.get(p);
  const all = [p.title, p.name, p.branch, p.author, ...(p.pulls ?? []).map(l => `#${l.number}`), p.person, p.on, p.blockedBy, p.next, p.repair?.available ? "" : p.repair?.owner,
    ...(p.agents ?? []).flatMap(a => [a.name, a.session]),
    ...((p.stack?.members ?? []).flatMap(m => [m.branch, m.title, m.sha, `#${m.pr}`])), ...Object.values(p.evidence ?? {}), ...(p.passed ?? []), ...(p.unproven ?? []), p.pull ? `#${p.pull.number}` : "", ...(p.folders ?? []).map(folderName)].join(" ").toLowerCase();
  indexed.set(p, all);
  return all;
}

// Only the start of a hash counts, as "add" or "fee" could be anywhere in one.
const isHash = word => /^[0-9a-f]{7,40}$/.test(word);

// matcher returns what tells whether work matches a search, or null without one.
export function matcher(text) {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  return words.length ? p => {
    const all = searchText(p);
    return words.every(w => all.includes(w) || isHash(w) && p.sha?.startsWith(w));
  } : null;
}

// overview lists some of all work that is on its way, its sections in the order of the river. A
// stack is only listed where all of it is.
export function overview(upper, pieces) {
  const of = closedOf(pieces);
  const rest = upper.map(s => [s, lines(s.key, s.pieces.filter(p => !p.group || s.pieces.includes(furthest(p.group))), 3).filter(Boolean)]).filter(([, listed]) => listed.length);
  if (!of.length && !rest.length) return [];
  return [...rest.flatMap(([s, listed]) => [heading(s.name), ...listed]),
    of.length ? more("closed", plural(of.length, "closed pull request"), ...lines("closed", of)) : null];
}

// landedLine leads to a commit in the history, and says who made it and how far it got.
function landedLine({ sha, title, time, where, ...c }) {
  const b = line("button", { sign: dot("landed"), title, by: [personOf(c), pullsShort(c), where].filter(Boolean).join(" · "), time: age(since(time)).replace("under ", "<") });
  b.type = "button";
  b.dataset.show = b.dataset.key = `commit ${sha}`;
  return b;
}

// listMatches lists the work on its way that a search finds, and then what has landed.
export function listMatches(stretches, landed, matches, by) {
  const found = stretches.map(s => ({ ...s, pieces: s.pieces.filter(matches) })).filter(s => s.pieces.length), commits = landed.filter(matches);
  const count = found.reduce((n, s) => n + s.pieces.length, commits.length);
  const title = el("h2", "", count === 1 ? "1 match" : `${count} matches`);
  if (!count) return [title, none("Try part of a title, a name, a pull request, an agent session or a folder.")];
  const later = commits.slice(atFirst);
  return [title, ...by ? grouped(found.flatMap(s => s.pieces), by) : found.flatMap(s => [heading(s.name), ...lines(`found ${s.key}`, s.pieces)]),
    ...commits.length ? [heading("Landed"), ...commits.slice(0, atFirst).map(landedLine)] : [],
    later.length ? more("rest landed", `Show ${later.length} more`, ...later.map(landedLine)) : null].filter(Boolean);
}
