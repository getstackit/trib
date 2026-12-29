// Shows what a promotion would change and lets a person decide. What it shows comes from
// manifest.json, and is about one commit, whatever becomes ready in the meantime.
import { going, last, underWay, waiting } from "./deployment.js";
import { held, lacking } from "./offers.js";
import { below } from "./address.js";
import { more, releasesButton } from "./lists.js";
import { opens } from "./parts/commit.js";
import { icon } from "./parts/icon.js";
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
  b.dataset.do = b.dataset.key = what;
  return b;
};

const question = name => name === "stable_version" ? "Stable version" : name;

function decide(data, m) {
  const e = now(data), stage = data.stages.find(s => s.name === m.stage), to = short(m.to.sha);
  if (looking.sent === m.to.sha && e?.running === m.to.sha && last(e)?.state === "done") return el("p", "", `${m.stage} runs ${to} now${{ passed: ", and it passed there", failed: ", but its checks fail there" }[stage.state] ?? ", and trib is checking it"}.`);
  const lacks = m.refused && m.to.sha === e?.ready && lacking(data, stage);
  if (m.refused) return el("p", "why", lacks ? `It can’t be promoted yet. ${lacks.why} ${lacks.wait}`.trim() : `It can’t be promoted: ${m.refused}.`);
  if (!e) return null;
  if (m.from !== (e.running ?? "")) return el("div", "decide", el("p", "why", `${m.stage} runs something else since you opened this.`), press("Look again", "again", "fold"));
  if (underWay(data, stage) || looking.sent && !going(data, stage)) return going(data, stage) ? null : el("p", "detail", "Asked trib watch to do it.");
  const again = m.from === m.to.sha && e.strays?.length; // part of it runs something else
  if (m.from === m.to.sha && last(e)?.state !== "failed" && !again) return null;
  if (!e.deploys) return el("p", "detail", `Deploy ${to} your usual way, and trib checks it there.`);
  if (document.documentElement.dataset.looks !== undefined) return el("p", "detail", "You can look at this. Only people who can push to the repository can promote it.");
  const names = m.asks ?? e.asks ?? [];
  if (!data.promotes) return el("div", "decide", el("p", "detail", "To do it, run this from a clone. This page can’t, because no trib watch asks it what to promote."),
    el("pre", "", `trib promote -from ${m.from ? short(m.from) : "unknown"}${names.map(name => ` -with ${name}=…`).join("")} ${m.stage} ${to}`));
  if (looking.sending) return el("p", "detail", "Sending");
  if (!looking.sure && names.length) {
    const form = el("form", "decide", el("p", "detail", "These answers go into the release history. Keep secrets out."));
    form.dataset.do = "sure";
    for (const name of names) {
      const input = el("input", "typed");
      Object.assign(input, { name, required: true, maxLength: 200, autocomplete: "off", pattern: ".*\\S.*" });
      if (name === "stable_version") {
        input.placeholder = "1.2.3 or v1.2.3";
        input.pattern = "v?(0|[1-9][0-9]*)([.](0|[1-9][0-9]*)){2}";
        input.title = "Enter a stable version such as 1.2.3 or v1.2.3";
      }
      input.dataset.key = `answer ${m.stage} ${m.to.sha} ${name}`;
      input.setAttribute("value", looking.answers?.[name] ?? "");
      form.append(el("label", "question", question(name), input));
    }
    const submit = el("button", "go", "Continue to confirmation");
    submit.dataset.key = "sure";
    submit.type = "submit";
    form.append(submit);
    return form;
  }
  if (!looking.sure) return el("div", "decide", press("Continue to confirmation", "sure"));
  const target = el("p", "", again ? `All of ${m.stage} will run ${to} again.` : `${m.stage} will run ${to}${m.from ? ` instead of ${short(m.from)}` : ""}.`);
  for (const [name, answer] of Object.entries(looking.answers ?? {})) target.append(el("span", "answer", question(name), " ", el("strong", "", answer)));
  target.tabIndex = -1;
  target.dataset.key = "confirm";
  const version = looking.answers?.stable_version;
  const action = version ? `Release v${version.replace(/^v/, "")}` : again ? `Restore ${to} on ${m.stage}` : m.back ? `Roll back ${m.stage} to ${to}` : `Promote ${to} to ${m.stage}`;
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
  title.tabIndex = -1;
  title.dataset.key = "release-title";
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
  choice.dataset.do = "choose";
  choice.dataset.key = "choice";
  choice.setAttribute("aria-label", "Commit to promote");
  const field = el("span", "pick field", choice, icon("down"));
  const relied = m.changes.filter(c => !c.gone && c.proof.length && c.proof.every(p => p.by === "commit")).length;
  const relies = relied ? ` · ${relied} ${relied === 1 ? "relies" : "rely"} on checks that whoever made them ran` : "";
  // The answers have a place of their own, so they aren't said again in a line.
  const gaps = m.changes.filter(c => !c.gone && c.proof.some(p => p.by === "none"));
  // Only replace the exact manifest summary accounted for by the detailed list.
  const summary = gaps.length ? `Nothing says that ${plural(gaps.length, "change")} passed the checks.` : null;
  const told = attested(m), look = m.look.filter(l => l !== summary && !told.some(f => f.attested.answers.some(a => l.startsWith(`${a.question} Answer by `))));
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
    ...(look.length ? [el("h3", "part", "Review before promoting"), el("ul", "look", ...look.map(l => el("li", "", l)))] : []),
    missingProof(m, gaps),
    busy ? el("p", "why", busy, " ", follow) : null, error, decide(data, m),
    later ? el("p", "detail", `What is newer isn’t ready for ${m.stage}: ${later}.`) : null,
    ...(m.changes.length ? [el("h3", "part", m.back ? "It would take away" : "It would bring"), ...m.changes.map(c => change(c)),
      m.from && m.from !== m.to.sha ? opens(`${m.from}..${m.to.sha}`, "View all code") : null] : [])];
}
