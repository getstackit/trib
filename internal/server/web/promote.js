// Shows what a promotion would change and lets a person decide. What it shows comes from
// manifest.json, and is about one commit, whatever becomes ready in the meantime.
import { below } from "./address.js";
import { skipped, waitingFixes } from "./hotfixes.js";
import { lanesOf } from "./lanes.js";
import { more, releasesButton } from "./lists.js";
import { opens } from "./parts/commit.js";
import { icon } from "./parts/icon.js";
import { line } from "./parts/line.js";
import { stats } from "./parts/stats.js";
import { age, el, list, plural, short, since } from "./words.js";

const looking = { stage: null };
let redraw = () => {};

const now = data => data.stages.find(s => s.name === looking.stage)?.environment;
const last = e => e?.promotions?.[0];
const waiting = (data, stage) => data.asked?.find(a => a.stage === stage);

const trouble = { failed: " (failed)", stuck: " (can’t be checked)", quiet: " (gone quiet)" };

// held says what the commits wait for that can't go to a stage yet, or nothing if there are none.
function held(data, s) {
  const e = s.environment, before = data.stages.slice(0, data.stages.findIndex(o => o.name === e.after) + 1);
  let counted = 0; // how many of the newest commits wait for an earlier stage
  const parts = before.flatMap(o => {
    const n = Math.min(o.behind, e.behind) - counted;
    if (n <= 0) return [];
    counted += n;
    return [[n, `${o.name}${trouble[o.state] ?? ""}`]];
  }).reverse();
  return parts.map(([n, what], i) => i ? `${n} for ${what}` : `${plural(n)} waiting for ${what}`).join(", ");
}

// lacking says why the newest commit that passed can't replace what a stage runs, because that
// has a hotfix which the commit lacks, and what to wait for. It says nothing if it can.
export function lacking(data, s) {
  const e = s.environment, main = data.branch.replace(/^origin\//, ""), place = sha => data.commits.findIndex(c => c.sha === sha), ready = place(e?.ready);
  // A commit that isn't in the report is older than all that are.
  const older = (a, b) => b < 0 || a >= 0 && a < b;
  const fix = e?.ready && e.hotfix?.fixes.find(f => f.live && !(f.in && (f.in === e.ready || older(ready, place(f.in)))));
  // Trib says so too, for reasons that this doesn't know.
  if (!fix) return e?.ready && e.refused ? { why: `${short(e.ready)} passed ${e.after}, but ${e.refused}.`, wait: "" } : null;
  const why = `${short(e.ready)} passed ${e.after}, but it doesn’t have the hotfix “${fix.title}” that ${s.name} runs. Promoting it would take that out again.`;
  if (!fix.in) return { why, wait: e.hotfix.merge?.state === "returned" ? `The hotfix has to get into ${main} first, and trib couldn’t merge it.` : `Wait until the hotfix is in ${main} and has passed ${e.after}.` };
  const at = place(fix.in), next = data.stages.find(o => o.behind > at), lane = next && lanesOf(data).find(l => l.key === `next ${next.name}` && l.to <= at);
  return { why, wait: `Wait for ${short(data.commits[lane ? lane.to : at].sha)}, which has it${lane ? ` (${lane.note})` : next ? ` and still has to pass ${next.name}` : ""}.` };
}

// offers says what could be promoted to each destination, where it comes from,
// and why the rest can't. A hotfix and the branch can both be ready, and people choose.
export function offers(data, stages = data.stages.filter(s => s.environment?.deploys && !s.environment.automatic)) {
  const main = data.branch.replace(/^origin\//, ""), place = sha => data.commits.findIndex(c => c.sha === sha);
  return stages.map(s => {
    const e = s.environment, busy = underWay(data, s), fixes = waitingFixes(s), from = [], ready = place(e.ready);
    if (fixes.length && !busy) from.push({ name: "hotfix", hotfix: true, commit: fixes[0].sha, title: fixes[0].title,
      note: [fixes.length > 1 ? `the newest of ${fixes.length}` : "", `goes on top of what ${s.name} runs`, skipped(fixes)].filter(Boolean).join(" · ") });
    const lacks = busy ? null : lacking(data, s);
    if (e.ready && !busy && !lacks) {
      const has = fixes.length && fixes.every(f => f.in && ready >= 0 && place(f.in) >= ready);
      from.push({ name: main, commit: e.ready, newer: e.newer, passed: `passed ${e.after}`, title: data.commits[ready]?.title ?? short(e.ready),
        note: [e.newer > 1 ? `and ${plural(e.newer - 1, "earlier commit")}` : "", `passed ${e.after}`, has ? `has the ${fixes.length > 1 ? "hotfixes" : "hotfix"} too` : ""].filter(Boolean).join(" · ") });
    }
    const news = going(data, s), checked = from.length ? e.hotfix?.requests?.filter(r => r.state === "checking") ?? [] : [];
    // It goes on top of what runs there, so that had better not change now.
    const caution = checked.length ? `The hotfix “${checked[0].title}” is being checked on top of what ${s.name} runs now. If you promote something else first, it has to start over.` : "";
    // The latest version can still be waiting for work to land through it.
    const current = Boolean(e.running) && e.running === data.commits[0]?.sha && ["passed", "waiting"].includes(s.state)
      && !e.strays?.length && !e.ready && !fixes.length && !news && !busy;
    const rest = lacks ? `${lacks.why} ${lacks.wait}`.trim() : held(data, s) || (!from.length && e.same ? "No deployment needed." : "");
    return { stage: s.name, runs: e.running, current, moving: Boolean(busy), from, news, caution, bad: last(e)?.state === "failed" || last(e)?.state === "refused",
      rest: busy || current ? "" : rest };
  });
}

export const underWay = (data, s) => waiting(data, s.name) || last(s.environment)?.ended === undefined && last(s.environment);

// going says how the last promotion of a stage went, while that is news.
export function going(data, s) {
  const asked = waiting(data, s.name), p = last(s.environment);
  if (asked) return `Promoting ${short(asked.commit)}: waiting for trib watch to pick it up.`;
  if (!p || p.ended && (p.state === "done" && !p.why || since(p.ended) > 86400)) return "";
  const what = { deploying: `Deploying ${short(p.commit)}, asked by ${p.by || "somebody"} ${age(since(p.time))} ago`, failed: `Deploying ${short(p.commit)} failed`, refused: `${short(p.commit)} was refused`, done: `${s.name} runs ${short(p.commit)}` }[p.state];
  return `${what}${p.why ? `: ${p.why}` : ""}.`;
}

// shownCommit is the commit that the page shows, once that is known.
export const shownCommit = () => looking.manifest?.to.sha;

export function open(stage, commit, draw) {
  redraw = draw;
  Object.assign(looking, { stage, commit, manifest: null, error: "", sure: false, sending: false, sent: "" });
  return load();
}

async function get(path, params) {
  const reply = await fetch(below(`${path}?${new URLSearchParams(params)}`));
  if (!reply.ok) throw new Error((await reply.text()).trim() || reply.status);
  return reply;
}

async function load() {
  const { stage, commit } = looking, same = () => looking.stage === stage && looking.commit === commit;
  try {
    const manifest = await (await get("manifest.json", { stage, commit: commit ?? "" })).json();
    if (same()) looking.manifest = manifest;
  } catch (err) {
    if (same()) looking.error = String(err.message);
  }
  redraw();
}

export async function act(what) {
  const m = looking.manifest;
  if (what === "sure" || what === "no") looking.sure = what === "sure";
  if (what === "again") return open(looking.stage, looking.commit, redraw);
  if (what === "yes" && m && !m.refused && !looking.sending) {
    looking.sending = true;
    looking.error = "";
    redraw();
    try {
      const reply = await fetch(below("promote"), { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ stage: m.stage, commit: m.to.sha, from: m.from }) });
      if (!reply.ok) throw new Error((await reply.text()).trim() || reply.status);
      looking.sent = m.to.sha;
    } catch (err) {
      looking.error = String(err.message);
    }
    looking.sending = looking.sure = false;
  }
  redraw();
}

const words = { commit: "before committing", land: "before landing", run: "", later: "on a later commit", none: "not proven" };

function proven(proofs) {
  const by = Map.groupBy(proofs, p => p.by);
  return [...by].map(([how, of]) => how === "none" ? `${list(of.map(p => p.name))}: nothing says that it passed`
    : how === "skipped" ? `${list(of.map(p => p.name))} skipped`
    : `${list(of.map(p => p.name))} passed${words[how] ? ` ${words[how]}` : ""}`).join(", ");
}

// change draws a piece of work that a promotion brings, or brought. Its key starts with within, where the same one can be in several lists.
export function change(c, within = "") {
  const d = more(`${within}change ${c.sha}`, line("summary", { title: c.title, time: age(since(c.time)).replace("under ", "<"),
    by: c.gone ? "taken out again" : c.had ? "ran there already, as a hotfix" : c.proof.some(p => p.by === "none") ? "not proven" : [stats({ ...c, files: c.files.length })] }),
    el("p", "detail", `${short(c.sha)} · ${c.made.join(" with ")}`),
    c.gone || c.proof.length ? el("p", "detail", c.gone || proven(c.proof)) : null,
    el("ul", "files", ...c.files.map(f => el("li", "", f))), opens(c.sha));
  d.className = "piece change";
  return d;
}

const press = (label, what, className = "go") => {
  const b = el("button", className, label);
  b.type = "button";
  b.dataset.act = b.dataset.key = what;
  return b;
};

function decide(data, m) {
  const e = now(data), stage = data.stages.find(s => s.name === m.stage), to = short(m.to.sha);
  const verb = m.back ? "Go back to" : "Promote";
  if (looking.sent === m.to.sha && e?.running === m.to.sha && last(e)?.state === "done") return el("p", "", `${m.stage} runs ${to} now${{ passed: ", and it passed there", failed: ", but its checks fail there" }[stage.state] ?? ", and trib is checking it"}.`);
  const lacks = m.refused && m.to.sha === e?.ready && lacking(data, stage);
  if (m.refused) return el("p", "why", lacks ? `It can’t be promoted yet. ${lacks.why} ${lacks.wait}`.trim() : `It can’t be promoted: ${m.refused}.`);
  if (!e) return null;
  if (m.from !== (e.running ?? "")) return el("div", "decide", el("p", "why", `${m.stage} runs something else since you opened this.`), press("Look again", "again"));
  if (underWay(data, stage) || looking.sent && !going(data, stage)) return going(data, stage) ? null : el("p", "detail", "Asked trib watch to do it.");
  const again = m.from === m.to.sha && e.strays?.length; // part of it runs something else
  if (m.from === m.to.sha && last(e)?.state !== "failed" && !again) return null;
  if (!e.deploys) return el("p", "detail", `Deploy ${to} your usual way, and trib checks it there.`);
  if (document.documentElement.dataset.looks !== undefined) return el("p", "detail", "You can look at this. Only people who can push to the repository can promote it.");
  if (e.asks?.length && !again) return el("div", "decide", el("p", "detail", `${m.stage} asks for ${list(e.asks)}, so run this from a clone.`),
    el("pre", "", `trib promote -from ${m.from ? short(m.from) : "unknown"}${e.asks.map(name => ` -with ${name}=…`).join("")} ${m.stage} ${to}`));
  if (!data.promotes) return el("div", "decide", el("p", "detail", "To do it, run this from a clone. This page can’t, because no trib watch asks it what to promote."),
    el("pre", "", `trib promote -from ${m.from ? short(m.from) : "unknown"} ${m.stage} ${to}`));
  if (looking.sending) return el("p", "detail", "Sending");
  if (!looking.sure) return el("div", "decide", press(again ? `Put ${to} back` : m.back ? `${verb} ${to}` : `Promote ${to} to ${m.stage}`, "sure"));
  return el("div", "decide", el("p", "", again ? `All of ${m.stage} will run ${to} again.` : `${m.stage} will run ${to}${m.from ? ` instead of ${short(m.from)}` : ""}.`), press(again ? "Yes, put it back" : `Yes, ${verb.toLowerCase()} it`.replace("go back to it", "go back"), "yes"), press("Not now", "no", "fold"));
}

// attested lists what whoever made the hotfixes that would go there answered to the project's questions.
const attested = m => m.verification !== "hotfix" || m.back ? [] : (m.hotfixes ?? []).filter(f => f.attested?.answers?.length && m.changes.some(c => c.sha === f.sha));

function answersOf(f, several) {
  const { person, agent, answers } = f.attested, by = [agent?.name, person].filter(Boolean).join(" for ") || "whoever made it";
  return el("div", "", el("p", "detail", `Answered by ${by}${several ? `, about “${f.title}”` : ""}`),
    el("dl", "answers", ...answers.flatMap(a => [el("dt", "", a.question), el("dd", "", a.answer)])));
}

// Name the exact checks without making someone open each change in turn.
function missingProof(m) {
  const gaps = m.changes.filter(c => !c.gone && c.proof.some(p => p.by === "none"));
  if (!gaps.length) return null;
  const notes = more(`missing ${m.stage} ${m.to.sha}`, `Missing check evidence on ${plural(gaps.length, "change")}`,
    ...gaps.map(c => el("p", "", `${short(c.sha)} · ${c.title} — ${list(c.proof.filter(p => p.by === "none").map(p => p.name))}`)));
  notes.className = "review-notes";
  return notes;
}

// view draws it all.
export function view(data) {
  const m = looking.manifest, current = m && m.from === m.to.sha && now(data)?.running === m.from;
  const kind = m?.back ? "rollback" : m?.verification === "hotfix" ? "hotfix" : "release";
  const title = el("h2", "", current ? `Versions for ${m.stage}` : `Review ${kind} to ${looking.stage}`);
  const error = looking.error ? el("p", "why", looking.error) : null;
  if (!m) return [title, error ?? el("p", "none", "Loading")];
  // A preview can name a commit outside the most recent choices.
  const candidates = m.choices ?? [];
  const options = candidates.some(c => c.sha === m.to.sha) ? candidates : [{ ...m.to, verification: m.verification }, ...candidates];
  const stage = data.stages.find(s => s.name === m.stage), option = c => {
    const status = c.verification ? ` · ${c.verification} ·` : "";
    const live = c.sha === stage?.environment?.running;
    const o = el("option", "", `${live ? "Current · " : ""}${short(c.sha)}${status} ${c.title}`);
    o.value = c.sha;
    if (c.sha === m.to.sha) o.setAttribute("selected", "");
    return o;
  };
  // Hotfixes are on a branch of their own, so they are apart from the others.
  const choice = el("select", "", ...[["Hotfixes", true], [data.branch.replace(/^origin\//, ""), false]].map(([name, fix]) => {
    const group = el("optgroup", "", ...options.filter(c => (c.verification === "hotfix") === fix).map(option));
    group.label = name;
    return group.children.length ? group : null;
  }));
  choice.id = "choice";
  choice.dataset.key = "choice";
  choice.setAttribute("aria-label", "Commit to promote");
  const field = el("span", "pick field", choice, icon("down"));
  const relied = m.changes.filter(c => !c.gone && c.proof.length && c.proof.every(p => p.by === "commit")).length;
  const relies = relied ? ` · ${relied} ${relied === 1 ? "relies" : "rely"} on checks that whoever made them ran` : "";
  // The answers have a place of their own, so they aren't said again in a line.
  const told = attested(m), look = m.look.filter(l => !told.some(f => f.attested.answers.some(a => l.startsWith(`${a.question} Answer by `))));
  const busy = stage ? going(data, stage) : "", later = stage?.environment ? held(data, stage) : "";
  const p = stage && last(stage.environment);
  let follow = null;
  if (busy && !waiting(data, m.stage) && /^https:\/\//.test(p?.url ?? "")) {
    follow = el("a", "", "Follow the deployment");
    follow.href = p.url;
    follow.append(" ", icon("leaves"));
  }
  const previous = stage?.environment?.promotions?.find(p => p.state === "done" && p.ended);
  const deployed = previous && `${current && previous.commit === m.from ? "Deployed" : `Last deployed ${short(previous.commit)}`} ${age(since(previous.ended))} ago`;
  const proof = m.proof.length ? el("p", "detail", `This commit: ${proven(m.proof)}.`) : null;
  const passed = current && m.proof.length && m.proof.every(p => ["commit", "land", "run"].includes(p.by));
  return [title,
    m.from === m.to.sha ? null : el("p", "release", el("span", "sha", m.from ? short(m.from) : "Unknown"),
      ` → ${short(m.to.sha)}${m.back ? " · Rollback" : ""}`),
    current ? null : el("p", "candidate", m.to.title),
    m.verification === "verified" && m.after && !current ? el("p", "detail", `Passed ${m.after}`) : null,
    field,
    el("div", "version-info", deployed ? el("span", "detail", deployed) : null,
      passed ? more(`proof ${m.stage} ${m.to.sha}`, `${plural(m.proof.length, "check")} passed`, proof) : null, releasesButton(m.stage, "All releases")),
    m.changes.length ? el("p", "detail", `${plural(m.changes.length, "change")} · `, stats(m), relies) : null,
    passed ? null : proof,
    ...(told.length ? [el("h3", "part", "About this hotfix"), ...told.map(f => answersOf(f, told.length > 1))] : []),
    ...(look.length ? [el("h3", "part", "Worth a look"), el("ul", "look", ...look.map(l => el("li", "", l)))] : []),
    missingProof(m),
    busy ? el("p", "why", busy, " ", follow) : null, error, decide(data, m),
    later ? el("p", "detail", `What is newer isn’t ready for ${m.stage}: ${later}.`) : null,
    ...(m.changes.length ? [el("h3", "part", m.back ? "It would take away" : "It would bring"), ...m.changes.map(c => change(c)),
      m.from && m.from !== m.to.sha ? opens(`${m.from}..${m.to.sha}`, "View all code") : null] : [])];
}
