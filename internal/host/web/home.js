// Draws the first page: what needs somebody in any project, and how work goes through each.
// Every line leads to the place on a project's own page that says the rest.
import { gateOf, headline, troubled } from "./page/rows.js";
import { chevron, dot, line } from "./page/parts/line.js";
import { offers } from "./page/offers.js";
import { underWay } from "./page/deployment.js";
import { needs, piecesOf, stretches } from "./page/work.js";
import { age, el, isWeb, personOf, plural, short, since } from "./page/words.js";
import { names } from "./page/names.js";

const hash = sha => sha.slice(0, 12);
export const at = (project, path = "") => `p/${encodeURIComponent(project)}/${path}`;
const placeAt = key => names[key]?.path ?? "";

function leads(href, parts) {
  const a = line("a", parts);
  a.href = a.dataset.focus = href;
  return a;
}

// doing says what somebody has to do about what is broken, or what trib does as long as that is nothing.
function doing({ facts, text }) {
  if (!facts) return text;
  const you = facts.at(-1), trib = facts.find(f => f.about === "Trib");
  return you.first === "Nothing to do yet." && trib ? trib.text.startsWith("is testing them") ? "trib is looking for the cause" : `trib ${trib.text}` : you.first ?? you.text;
}

// asked lists all that waits for somebody, in every project: what is broken, then what has to be
// approved or picked up, then what can be promoted.
export function asked(projects) {
  const broken = [], waiting = [], ready = [];
  for (const { name, problem, state } of projects) {
    if (problem && problem !== "starting") broken.push({ title: `${name} isn’t running`, by: problem, look: "trouble", to: at(name) });
    if (!state?.stages) continue;
    const h = headline(state), pieces = piecesOf(state);
    if (h.bad) broken.push({ title: h.title, by: [name, doing(h)].filter(Boolean).join(" · "), look: "trouble", to: at(name) });
    for (const n of needs(state, pieces)) if (n.key !== "flaky") {
      const url = n.pull && isWeb(n.pull.url) ? n.pull.url : "";
      waiting.push({ title: n.title, by: `${name} · ${n.note}`, look: n.pull ? "review" : "trouble", to: url || at(name, "needs"), press: url ? `Review #${n.pull.number}` : "" });
    }
    for (const o of offers(state)) for (const f of o.from) ready.push({ title: f.newer ? `${plural(f.newer)} to promote` : f.title, by: `${name} · to ${o.stage} · ${f.passed ?? "hotfix"}`,
      look: f.hotfix ? "hotfix" : "landed", to: at(name, `promote/${encodeURIComponent(o.stage)}/${hash(f.commit)}`), press: `Promote ${short(f.commit)}`, go: true });
  }
  return [...broken, ...waiting, ...ready];
}

export const ask = n => el("li", "", leads(n.to, { sign: dot(n.look), title: n.title, by: n.by, end: n.press ? el("span", n.go ? "go" : "go plain", n.press) : chevron(), loud: true }));

// calm says how a project is if somebody should know but doesn't have to do anything, such as during a pause.
export function calm(data) {
  const h = headline(data);
  return h.bad ? "" : h.title;
}

// leg is one part of a project's river, which leads to that part on its page.
function leg(href, className, ...children) {
  const a = el("a", `leg ${className}`.trim(), ...children);
  a.href = a.dataset.focus = href;
  return a;
}

// A place shows this many dots at most.
const fits = 9;

function place(project, s) {
  const n = s.pieces.length, a = leg(at(project, placeAt(s.key)), s.bad && n ? "bad" : n ? "" : "vacant", el("span", "pond", ...s.pieces.slice(0, fits).map(p => dot(`${p.state}${p.trouble ? " trouble" : ""}`)), n > fits ? el("span", "detail", `+${n - fits}`) : null),
    el("span", "detail", s.name), el("b", "", String(n)), n && s.note ? el("span", "detail", s.note) : null);
  return el("li", "", a);
}

// quietly is all of the river where nothing is on its way, so that it takes one line.
function quietly(project) {
  return el("li", "whole", leg(at(project), "vacant", el("span", "pond"), el("span", "detail", "Nothing on its way")));
}

// reached says what an environment, or the branch itself, is at.
function reached(project, { name, value, note, look, to }) {
  return el("li", "", leg(at(project, to), look === "trouble" ? "pier bad" : "pier", el("span", "pond", dot(look)), el("span", "detail", name), el("b", "", value), note ? el("span", "detail", note) : null));
}

const ago = time => `${age(since(time))} ago`.replace("under 1m ago", "just now");

function stops(data) {
  const main = data.branch.replace(/^origin\//, ""), gate = gateOf(data), tip = data.commits[0], failed = data.stages.some(s => !s.environment && s.state === "failed");
  const moving = data.stages.find(s => !s.environment && s.state === "checking");
  const last = data.stages.findLast(s => s.environment);
  return [tip && { name: main, value: failed ? "broken" : moving ? `${moving.name} running` : gate?.state === "passed" ? "passed" : `${plural(gate?.behind ?? 0)} to check`, note: `landed ${ago(tip.time)}`, look: failed ? "trouble" : moving ? "ready" : "landed", to: "history" },
    ...data.stages.filter(s => s.environment).map(s => {
      const e = s.environment, busy = underWay(data, s), bad = troubled(s), n = e.behind;
      return { name: s.name, value: bad ? "failing" : busy ? "deploying" : !e.running ? "unknown" : n ? `${n} behind` : "up to date", note: e.running ? short(e.running) : "", look: bad ? "trouble" : busy ? "ready" : s === last ? "runs" : "landed", to: `stages/${encodeURIComponent(s.name)}` };
    })].filter(Boolean);
}

// course draws a project's river from left to right, from what is being written to what people use.
export function course(project, data) {
  const pieces = piecesOf(data), upper = data.queue ? stretches(data, pieces).filter(s => ["drafts", "line", "checking"].includes(s.key) || s.pieces.length) : [];
  const none = upper.every(s => !s.pieces.length);
  const way = parts => {
    const n = el("ul", "", ...parts);
    n.style.setProperty("--n", parts.length);
    return n;
  };
  return el("div", "course", upper.length ? way(none ? [quietly(project)] : upper.map(s => place(project, s))) : null,
    way(stops(data).map(s => reached(project, s))));
}

// landed lists what landed last in a project.
export const landed = (project, data, most = 3) => el("ul", "latest", ...data.commits.slice(0, most).map(c => el("li", "", leads(at(project, `commits/${hash(c.sha)}`),
  { sign: dot("landed"), title: c.title, by: personOf(c), time: age(since(c.time)).replace("under ", "<") }))));
