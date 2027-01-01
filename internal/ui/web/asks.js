// What needs somebody in a project, for its page and for the list of all projects: what is broken,
// then what has to be approved or picked up, then what can be promoted. Flaky checks come last,
// because they hold up nothing.
import { going, lastDeployment, refusalNews, underWay } from "./deployment.js";
import { strandedFixes } from "./hotfixes.js";
import { needsOf, offers } from "./offers.js";
import { headline } from "./rows.js";
import { needs, piecesOf } from "./work.js";
import { plural, sentence, short } from "./words.js";

// doing says what somebody has to do about what is broken, or what trib does as long as that is nothing.
function doing({ facts, text }) {
  if (!facts) return text;
  const you = facts.at(-1), trib = facts.find(f => f.about === "Trib");
  return you.first === "Nothing to do yet." && trib ? trib.text.startsWith("is testing them") ? "trib is looking for the cause" : `trib ${trib.text}` : you.first ?? you.text;
}

// brokenIn has what the headline says, which the page of a project shows on top already.
function brokenIn(data) {
  const h = headline(data);
  return h.bad ? [{ kind: "broken", said: true, key: "headline", title: h.title, note: h.next?.replaceAll("`", "") || doing(h), look: "trouble" }] : [];
}

// undeployed lists the deployments that failed or were refused, until the next one or for a day.
const undeployed = data => data.stages.flatMap(s => {
  const e = s.environment, p = lastDeployment(e), refused = refusalNews(e) && e.promotions[0], runs = e?.running ? `${s.name} runs ${short(e.running)}` : "";
  const about = (p, title) => ({ kind: "broken", key: `deployment ${s.name} ${p.commit} ${p.time}`, title, note: [p.why, runs].filter(Boolean).join(" · "), look: "trouble", to: "environments" });
  return [refused ? about(refused, `Promoting ${short(refused.commit)} to ${s.name} was refused`) : null,
    p?.state === "failed" && !underWay(data, s) && going(data, s) ? about(p, `Deploying ${short(p.commit)} to ${s.name} failed`) : null].filter(Boolean);
});

const promotable = data => offers(data).flatMap(o => o.from.map(f => ({ kind: "ready", key: `ready ${o.stage} ${f.commit}`, promote: o.stage, commit: f.commit,
  ...f.hotfix ? { title: f.title, note: `to ${o.stage} · hotfix`, look: "hotfix", action: "Review" }
    : { title: `${f.newer ? plural(f.newer) : "A new version"} for ${o.stage}`, note: `${short(f.commit)} · ${f.note}`, look: "landed", action: "Review" } })));

// unagreed lists the versions that a hook holds until somebody does something. What only takes
// time isn't in it.
const unagreed = data => offers(data).filter(o => o.needs).flatMap(o => {
  const e = data.stages.find(s => s.name === o.stage).environment, open = needsOf(e).filter(n => ["waiting", "failed"].includes(n.state)), [n] = open.toSorted((a, b) => (b.state === "failed") - (a.state === "failed"));
  return n ? [{ kind: "ready", key: `needs ${o.stage} ${e.ready}`, title: `${e.newer ? plural(e.newer) : "A new version"} for ${o.stage}`, why: `${sentence(n.name)} ${n.state === "failed" ? "said no" : "is missing"}`,
    note: n.reason, look: n.state === "failed" ? "trouble" : "review", to: "environments" }] : [];
});

export function asksOf(data, pieces = piecesOf(data)) {
  const stranded = strandedFixes(data), branches = new Set(stranded.map(f => f.branch));
  const work = [...stranded, ...needs(data, pieces.filter(p => !branches.has(p.name)))].map(n => ({ kind: "work", look: n.pull ? "review" : "trouble", ...n }));
  const flaky = n => n.key === "flaky";
  return [...brokenIn(data), ...undeployed(data), ...work.filter(n => !flaky(n)), ...unagreed(data), ...promotable(data), ...work.filter(flaky).map(n => ({ ...n, look: "closed" }))];
}
