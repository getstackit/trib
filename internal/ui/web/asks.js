// What needs somebody in a project, for its inbox and for the list of all projects: what is broken,
// then what has to be approved or picked up, then what can be promoted. Flaky checks come last,
// because they hold up nothing.
import { going, lastDeployment, underWay } from "./deployment.js";
import { strandedFixes } from "./hotfixes.js";
import { offers } from "./offers.js";
import { headline } from "./rows.js";
import { needs, piecesOf } from "./work.js";
import { short } from "./words.js";

// doing says what somebody has to do about what is broken, or what trib does as long as that is nothing.
function doing({ facts, text }) {
  if (!facts) return text;
  const you = facts.at(-1), trib = facts.find(f => f.about === "Trib");
  return you.first === "Nothing to do yet." && trib ? trib.text.startsWith("is testing them") ? "trib is looking for the cause" : `trib ${trib.text}` : you.first ?? you.text;
}

// brokenIn has what the headline says. The dial is its key, because its title tells the time.
function brokenIn(data) {
  const h = headline(data);
  return h.bad ? [{ kind: "broken", key: `broken ${h.dial ?? h.title}`, title: h.title, note: h.next?.replaceAll("`", "") || doing(h), asks: h.facts?.at(-1).first, look: "trouble",
    to: h.show?.to ?? (h.dial ? `dial ${h.dial}` : "main"), open: h.show?.open, action: h.show ? "View output" : "" }] : [];
}

// undeployed lists the deployments that failed, until the next one or for a day.
const undeployed = data => data.stages.flatMap(s => {
  const e = s.environment, p = lastDeployment(e);
  return p?.state !== "failed" || underWay(data, s) || !going(data, s) ? [] : [{ kind: "broken", key: `deployment ${s.name} ${p.commit} ${p.time}`, title: `Deploying ${short(p.commit)} to ${s.name} failed`,
    note: [p.why, e.running ? `${s.name} runs ${short(e.running)}` : ""].filter(Boolean).join(" · "), look: "trouble", to: "environments" }];
});

// A newer version of the branch takes the place of the one before, and isn't news again.
const promotable = data => offers(data).flatMap(o => o.from.map(f => ({ kind: "ready", key: `ready ${o.stage}${f.hotfix ? ` ${f.commit}` : ""}`, title: f.title,
  note: `to ${o.stage} · ${f.hotfix ? "hotfix" : f.note}`, look: f.hotfix ? "hotfix" : "landed", promote: o.stage, commit: f.commit, action: f.hotfix ? "Review hotfix" : "Review release" })));

export function asksOf(data, pieces = piecesOf(data)) {
  const stranded = strandedFixes(data), branches = new Set(stranded.map(f => f.branch));
  const work = [...stranded, ...needs(data, pieces.filter(p => !branches.has(p.name)))].map(n => ({ kind: "work", look: n.pull ? "review" : "trouble", ...n }));
  const flaky = n => n.key === "flaky";
  return [...brokenIn(data), ...undeployed(data), ...work.filter(n => !flaky(n)), ...promotable(data), ...work.filter(flaky)];
}
