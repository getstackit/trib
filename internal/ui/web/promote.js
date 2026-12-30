// Shows what a promotion would change and lets a person decide. What it shows comes from
// manifest.json, and is about one commit, whatever becomes ready in the meantime.
import { deploymentJobs, going, last, underWay, waiting } from "./deployment.js";
import { held, lacking } from "./offers.js";
import { below } from "./address.js";
import { more, releasesButton } from "./lists.js";
import { opens } from "./parts/commit.js";
import { icon, mark } from "./parts/icon.js";
import { line } from "./parts/line.js";
import { stats } from "./parts/stats.js";
import { age, el, list, plural, short, since } from "./words.js";

let looking = { stage: null };
let redraw = () => {};

const now = data => data.stages.find(s => s.name === looking.stage)?.environment;
// shownCommit is the commit that the page shows, once that is known.
export const shownCommit = () => looking.manifest?.to.sha;

export function open(stage, commit, draw) {
  redraw = draw;
  looking = { stage, commit, manifest: null, error: "", sure: false, sending: false, sent: "" };
  return load();
}

async function get(path, params) {
  const reply = await fetch(below(`${path}?${new URLSearchParams(params)}`));
  if (!reply.ok) throw new Error((await reply.text()).trim() || reply.status);
  return reply;
}

async function load() {
  const review = looking, { stage, commit } = review;
  try {
    const manifest = await (await get("manifest.json", { stage, commit: commit ?? "" })).json();
    review.manifest = manifest;
  } catch (err) {
    review.error = String(err.message);
  }
  if (review === looking) redraw();
}

export async function act(what, answers) {
  // A request belongs to the review that sent it, even if somebody opens
  // another version of the same stage before the reply arrives.
  const review = looking;
  const m = review.manifest;
  if (what === "sure") review.answers = answers;
  if (what === "sure" || what === "no") review.sure = what === "sure";
  if (what === "again") return open(review.stage, review.commit, redraw);
  if (what === "yes" && review.sure && m && !m.refused && !review.sending) {
    review.sending = true;
    review.error = "";
    redraw();
    try {
      const reply = await fetch(below("promote"), { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ stage: m.stage, commit: m.to.sha, from: m.from, with: review.answers }) });
      if (!reply.ok) throw new Error((await reply.text()).trim() || reply.status);
      review.sent = m.to.sha;
    } catch (err) {
      review.error = String(err.message);
    }
    review.sending = review.sure = false;
  }
  if (review === looking) redraw();
}

const words = { commit: "Before committing", land: "Before landing", run: "After landing", later: "On a later commit", skipped: "Skipped", none: "Not proven" };

// proofs lists checks by when they passed. What is missing comes first.
function proofs(all, ...more) {
  const by = Map.groupBy(all, p => p.by), of = how => [el("dt", "", words[how] ?? how), el("dd", "", list(by.get(how).map(p => p.name)))];
  return el("dl", "proved", ...["none", "skipped", "later", "commit", "land", "run"].filter(how => by.has(how)).flatMap(of), ...more);
}

// makers says who wrote a change. Its first name can be a person or an agent.
const makers = c => c.made.join(" with ");

// change draws a piece of work that a promotion brings, or brought. Its key starts with within, where the same one can be in several lists.
export function change(c, within = "") {
  const d = more(`${within}change ${c.sha}`, line("summary", { title: c.title, time: age(since(c.time)).replace("under ", "<"),
    by: [el("span", "who", makers(c)), c.gone ? "taken out again" : c.had ? "ran there already, as a hotfix" : c.proof.some(p => p.by === "none") ? "not proven" : stats({ ...c, files: c.files.length })] }),
    el("p", "detail", short(c.sha), c.gone ? ` · ${c.gone}` : null),
    c.proof.length && !c.gone ? proofs(c.proof) : null,
    el("ul", "files", ...c.files.map(f => el("li", "", f))), opens(c.sha));
  d.className = "piece change";
  return d;
}

const press = (label, what, className = "go") => {
  const b = el("button", className, label);
  b.type = "button";
  b.dataset.do = b.dataset.key = what;
  return b;
};

// question writes the name of an answer as words. What it may be is up to the project's own deployment.
const question = name => (name[0].toUpperCase() + name.slice(1)).replace(/[_-]+/g, " ");

function decide(data, m) {
  const e = now(data), stage = data.stages.find(s => s.name === m.stage), to = short(m.to.sha);
  const moving = e && underWay(data, stage);
  // It got there, whoever asked for it, and what this says it would change is about before that.
  if (e && !moving && e.running === m.to.sha && (m.from !== m.to.sha || looking.sent === m.to.sha) && last(e)?.state !== "failed") return el("p", "", `${m.stage} runs ${to} now${{ passed: ", and it passed there", failed: ", but its checks fail there" }[stage.state] ?? ", and trib is checking it"}.`);
  if (moving) return going(data, stage) ? null : el("p", "detail", "Asked trib watch to do it.");
  if (!e || m.refused) return null;
  if (m.from !== (e.running ?? "")) return el("div", "decide", el("p", "why", `${m.stage} runs something else since you opened this.`), press("Look again", "again", "fold"));
  if (looking.sent && !going(data, stage)) return el("p", "detail", "Asked trib watch to do it.");
  const again = m.from === m.to.sha && e.strays?.length; // part of it runs something else
  if (m.from === m.to.sha && last(e)?.state !== "failed" && !again) return null;
  if (!e.deploys) return el("p", "detail", `Deploy ${to} your usual way, and trib checks it there.`);
  if (document.documentElement.dataset.looks !== undefined) return el("p", "detail", "You can look at this. Only people who can push to the repository can promote it.");
  const names = m.asks ?? e.asks ?? [];
  if (!data.promotes) return el("div", "decide", el("p", "detail", "To do it, run this from a clone. This page can’t, because no trib watch asks it what to promote."),
    el("pre", "", `trib promote -from ${m.from ? short(m.from) : "unknown"}${names.map(name => ` -with ${name}=…`).join("")} ${m.stage} ${to}`));
  const start = again ? `Restore ${m.stage}` : m.back ? `Roll back ${m.stage}` : `Promote to ${m.stage}`;
  if (looking.sending) return el("p", "detail", "Sending");
  if (!looking.sure && names.length) {
    const form = el("form", "decide", el("p", "detail", "These answers go into the release history. Keep secrets out."));
    form.dataset.do = "sure";
    for (const name of names) {
      const input = el("input", "typed");
      Object.assign(input, { name, required: true, maxLength: 200, autocomplete: "off", pattern: ".*\\S.*" });
      input.dataset.key = `answer ${m.stage} ${m.to.sha} ${name}`;
      input.setAttribute("value", looking.answers?.[name] ?? "");
      form.append(el("label", "question", question(name), input));
    }
    const submit = el("button", "go", start);
    submit.dataset.key = "sure";
    submit.type = "submit";
    form.append(submit);
    return form;
  }
  if (!looking.sure) return el("div", "decide", press(start, "sure"));
  const target = el("p", "", again ? `All of ${m.stage} will run ${to} again.` : `${m.stage} will run ${to}${m.from ? ` instead of ${short(m.from)}` : ""}.`);
  for (const [name, answer] of Object.entries(looking.answers ?? {})) target.append(el("span", "answer", question(name), " ", el("strong", "", answer)));
  target.tabIndex = -1;
  target.dataset.key = "confirm";
  const action = again ? `Restore ${to} on ${m.stage}` : m.back ? `Roll back ${m.stage} to ${to}` : `Promote ${to} to ${m.stage}`;
  return el("div", "decide", target, press("Not now", "no", "fold"), press(action, "yes"));
}

// attested lists what whoever made the hotfixes that would go there answered to the project's questions.
const attested = m => m.verification !== "hotfix" || m.back ? [] : (m.hotfixes ?? []).filter(f => f.attested?.answers?.length && m.changes.some(c => c.sha === f.sha));

function answersOf(f, several) {
  const { person, agent, answers } = f.attested, by = [agent?.name, person].filter(Boolean).join(" for ") || "whoever made it";
  return el("div", "", el("p", "detail", `Answered by ${by}${several ? `, about “${f.title}”` : ""}`),
    el("dl", "answers", ...answers.flatMap(a => [el("dt", "", a.question), el("dd", "", a.answer)])));
}

// Name the exact checks without making someone open each change in turn.
function missingProof(m, gaps) {
  const notes = more(`missing ${m.stage} ${m.to.sha}`, `Missing check evidence on ${plural(gaps.length, "change")}`,
    ...gaps.map(c => el("p", "", `${short(c.sha)} · ${c.title}: ${list(c.proof.filter(p => p.by === "none").map(p => p.name))}`)));
  notes.className = "review-notes";
  return notes;
}

// finding is one thing to know before deciding, with a sign for whether it is good.
const finding = (sign, ...content) => el("li", `finding ${sign}`, mark(sign), el("div", "", ...content));

// refusal says why a version can't go there, if it can't.
function refusal(data, m, stage) {
  if (!m.refused) return null;
  const lacks = stage && m.to.sha === stage.environment?.ready && lacking(data, stage);
  return finding("failed", lacks ? `It can’t be promoted yet. ${lacks.why} ${lacks.wait}`.trim() : `It can’t be promoted: ${m.refused}.`);
}

// passed says that the version got through what comes before, with every check behind a press.
function passed(data, m, current) {
  const stages = data.stages.map(s => s.name), missing = m.proof.filter(p => p.by === "none" || p.by === "skipped");
  const n = m.proof.filter(p => !missing.includes(p) && !stages.includes(p.name)).length;
  const hooks = (m.hooks ?? []).filter(h => h.state === "passed");
  const relied = m.changes.filter(c => !c.gone && c.proof.length && c.proof.every(p => p.by === "commit")).length;
  const through = m.verification === "verified" && m.after && !current ? m.after : "", counted = n ? plural(n, "check") : "";
  if (!through && !counted) return [];
  const label = through ? `Passed ${through}${counted ? ` and ${counted}` : ""}` : `${counted} passed`;
  const all = proofs(m.proof, ...hooks.length ? [el("dt", "", "Before promoting"), el("dd", "", ...hooks.flatMap((h, i) => [i ? el("br") : null, h.reason ? `${h.name}: ${h.reason}` : h.name]))] : []);
  return [finding("passed", more(`proof ${m.stage} ${m.to.sha}`, label, all,
      relied ? el("p", "detail", `${plural(relied, "change")} ${relied === 1 ? "relies" : "rely"} on checks that whoever made ${relied === 1 ? "it" : "them"} ran.`) : null)),
    ...["none", "skipped"].flatMap(how => {
      const names = list(missing.filter(p => p.by === how).map(p => p.name));
      return names ? [finding("alert", how === "none" ? `Nothing says that ${names} passed on this commit.` : `It skipped ${names}.`)] : [];
    })];
}

// view draws it all: which version, what is known about it and the decision, and then what it changes.
export function view(data) {
  const m = looking.manifest, stage = data.stages.find(s => s.name === looking.stage), e = stage?.environment;
  const current = m && m.from === m.to.sha && e?.running === m.from;
  const kind = m?.back ? "rollback" : m?.verification === "hotfix" ? "hotfix" : "release";
  const title = el("h2", "", current ? `Versions for ${m.stage}` : `Review ${kind} to ${looking.stage}`);
  title.tabIndex = -1;
  title.dataset.key = "release-title";
  const error = looking.error ? el("p", "why", looking.error) : null;
  if (!m) return [title, error ?? el("p", "none", "Loading")];
  // The answers have a place of their own, so they aren't said again in a line.
  const gaps = m.changes.filter(c => !c.gone && c.proof.some(p => p.by === "none"));
  // Only replace the exact manifest summary accounted for by the detailed list.
  const summary = gaps.length ? `Nothing says that ${plural(gaps.length, "change")} passed the checks.` : null;
  // A hook that passed is with the checks, because only what didn't needs a look.
  const good = (m.hooks ?? []).filter(h => h.state === "passed").map(h => `${h.name}${h.advisory ? " (advisory)" : ""} passed`);
  const told = attested(m), look = m.look.filter(l => l !== summary && !good.some(g => l === g || l.startsWith(`${g} — `))
    && !told.some(f => f.attested.answers.some(a => l.startsWith(`${a.question} Answer by `))));
  const busy = stage ? going(data, stage) : "", later = e ? held(data, stage) : "";
  const p = last(e), moving = e && underWay(data, stage);
  let follow = null;
  if (busy && !waiting(data, m.stage) && /^https:\/\//.test(p?.url ?? "")) {
    follow = el("a", "", "Follow the deployment");
    follow.href = p.url;
    follow.append(" ", icon("leaves"));
  }
  const refused = refusal(data, m, stage);
  const known = [...refused ? [refused] : [], ...passed(data, m, current), ...look.map(l => finding("alert", l)), ...gaps.length ? [finding("alert", missingProof(m, gaps))] : [],
    ...busy ? [finding(moving ? "running" : "alert", busy, " ", follow)] : []];
  const verdict = [known.length ? el("ul", "findings", ...known) : null,
    p?.commit === m.to.sha && !waiting(data, m.stage) ? deploymentJobs(p) : null,
    error, decide(data, m),
    later ? el("p", "detail", `What is newer isn’t ready for ${m.stage}: ${later}.`) : null].filter(Boolean);
  const count = plural(m.changes.length, "change");
  return [title, picker(data, m, e), replaced(m, e, current),
    verdict.length ? el("div", "verdict", ...verdict) : null,
    ...(told.length ? [el("h3", "part", "About this hotfix"), ...told.map(f => answersOf(f, told.length > 1))] : []),
    ...(m.changes.length ? [el("div", "brings", el("h3", "part", m.back ? `Takes away ${count}` : count), el("span", "detail", stats(m)),
      m.from && m.from !== m.to.sha ? opens(`${m.from}..${m.to.sha}`, "View all code") : null), ...m.changes.map(c => change(c))] : [])];
}

// picker says which version this is about, and leads to the others.
function picker(data, m, e) {
  // A preview can name a commit outside the most recent choices.
  const candidates = m.choices ?? [];
  const options = candidates.some(c => c.sha === m.to.sha) ? candidates : [{ ...m.to, verification: m.verification }, ...candidates];
  const option = c => {
    // Most are verified, so only the others say what they are. Hotfixes have a heading.
    const status = ["verified", "hotfix", undefined].includes(c.verification) ? "" : ` · ${c.verification}`;
    const o = el("option", "", `${c.sha === e?.running ? "Current · " : ""}${short(c.sha)}${status} · ${c.title}`);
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
  choice.dataset.do = "choose";
  choice.dataset.key = "choice";
  choice.setAttribute("aria-label", "Commit to promote");
  return el("span", "pick field", choice, icon("down"));
}

// replaced says what runs there before this, and leads to what ran there earlier.
function replaced(m, e, current) {
  const done = e?.promotions?.find(p => p.state === "done" && p.ended && p.commit === m.from), when = done ? `eployed ${age(since(done.ended))} ago` : "";
  const says = current ? when && `D${when}` : m.from ? `Replaces ${short(m.from)}${when ? `, d${when}` : ""}` : "";
  return el("div", "version-info", says ? el("span", "detail", says) : null, releasesButton(m.stage));
}
