// Shows what a promotion would change and lets a person decide. What it shows comes from
// manifest.json, and is about one commit, whatever becomes ready in the meantime.
import { deploymentJobs, going, lastDeployment, refusalNews, underWay, waiting } from "./deployment.js";
import { held, lacking } from "./offers.js";
import { below } from "./address.js";
import { more, releasesButton, rollbackButton } from "./lists.js";
import { maxPromotionAnswerBytes } from "./names.js";
import { promotes } from "./parts.js";
import { canGoBack } from "./rollback.js";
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

const utf8 = new TextEncoder();

// Match Go's TrimSpace, IsControl and byte length for promotion answers.
function answerProblem(value) {
  if (!/\P{White_Space}/u.test(value)) return "Enter an answer.";
  if (/\p{Cc}/u.test(value)) return "Remove control characters, including line breaks and tabs.";
  const bytes = utf8.encode(value).length;
  return bytes > maxPromotionAnswerBytes ? `Use at most ${maxPromotionAnswerBytes} bytes. This answer uses ${bytes}.` : "";
}

function answerForm(m, names, start) {
  const review = looking;
  const form = el("form", "decide", el("p", "detail", "These answers go into the release history. Keep secrets out."));
  form.dataset.do = "sure";
  form.noValidate = true;
  const checks = names.map(name => {
    const input = el("input", "typed");
    Object.assign(input, { id: `promotion-answer-${name}`, name, required: true, autocomplete: "off" });
    input.dataset.key = `answer ${m.stage} ${m.to.sha} ${name}`;
    const label = el("label", "", question(name));
    label.htmlFor = input.id;
    const error = el("span", "detail trouble");
    error.id = `${input.id}-error`;
    error.hidden = true;
    error.setAttribute("aria-live", "polite");
    input.setAttribute("aria-describedby", error.id);
    function showProblem(value) {
      const problem = answerProblem(value);
      if (error.textContent !== problem) error.textContent = problem;
      error.hidden = !problem;
      if (problem) input.setAttribute("aria-invalid", "true");
      else input.removeAttribute("aria-invalid");
      return problem;
    }
    if (review.answers && Object.hasOwn(review.answers, name)) {
      input.setAttribute("value", review.answers[name]);
      showProblem(input.value);
    }
    const check = () => {
      review.answers = { ...review.answers, [name]: input.value };
      return showProblem(input.value) ? input : null;
    };
    input.addEventListener("input", check);
    form.append(el("div", "question", label, input, error));
    return check;
  });
  form.addEventListener("submit", event => {
    const invalid = checks.map(check => check()).find(Boolean);
    if (!invalid) return;
    event.preventDefault();
    event.stopPropagation();
    invalid.focus();
  });
  const submit = el("button", "go", start);
  submit.dataset.key = "sure";
  submit.type = "submit";
  form.append(submit);
  return form;
}

function decide(data, m) {
  const e = now(data), stage = data.stages.find(s => s.name === m.stage), to = short(m.to.sha);
  const moving = e && underWay(data, stage);
  // It got there, whoever asked for it, and what this says it would change is about before that.
  if (e && !moving && e.running === m.to.sha && (m.from !== m.to.sha || looking.sent === m.to.sha) && lastDeployment(e)?.state !== "failed") return el("p", "", `${m.stage} runs ${to} now${{ passed: ", and it passed there", failed: ", but its checks fail there" }[stage.state] ?? ", and trib is checking it"}.`);
  if (moving) return going(data, stage) ? null : el("p", "detail", "Asked trib watch to do it.");
  if (!e || m.refused) return null;
  if (m.from !== (e.running ?? "")) return el("div", "decide", el("p", "why", `${m.stage} runs something else since you opened this.`), press("Look again", "again", "fold"));
  if (looking.sent && !going(data, stage) && !refusalNews(e)) return el("p", "detail", "Asked trib watch to do it.");
  const again = m.from === m.to.sha && e.strays?.length; // part of it runs something else
  if (m.from === m.to.sha && lastDeployment(e)?.state !== "failed" && !again) return null;
  if (!e.deploys) return el("p", "detail", `Deploy ${to} your usual way, and trib checks it there.`);
  if (document.documentElement.dataset.looks !== undefined) return el("p", "detail", "You can look at this. Only people who can push to the repository can promote it.");
  const names = m.asks ?? e.asks ?? [];
  if (!data.promotes) return el("div", "decide", el("p", "detail", "To do it, run this from a clone. This page can’t, because no trib watch asks it what to promote."),
    el("pre", "", `trib promote -from ${m.from ? short(m.from) : "unknown"}${names.map(name => ` -with ${name}=…`).join("")} ${m.stage} ${to}`));
  const start = again ? `Restore ${m.stage}` : m.back ? `Roll back ${m.stage}` : `Promote to ${m.stage}`;
  if (looking.sending) return el("p", "detail", "Sending");
  if (!looking.sure && names.length) return answerForm(m, names, start);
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
const finding = (sign, ...content) => el("li", `known ${sign}`, mark(sign), el("div", "", ...content));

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
  const title = el("h2", "", current ? `Running on ${m.stage}` : m?.back ? `Roll back ${m.stage}` : `Review ${m?.verification === "hotfix" ? "hotfix" : "what goes"} to ${looking.stage}`);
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
  // Why it can't be promoted names the hooks that it still needs.
  const needed = stage && m.refused && m.to.sha === e?.ready && lacking(data, stage)?.needs ? (e.hooks ?? []).filter(h => !h.advisory && h.state !== "passed").map(h => `${h.name} ${h.state}`) : [];
  const told = attested(m), look = m.look.filter(l => l !== summary && ![...good, ...needed].some(g => l === g || l.startsWith(`${g} — `))
    && !told.some(f => f.attested.answers.some(a => l.startsWith(`${a.question} Answer by `))));
  const busy = stage ? going(data, stage) : "", later = e ? held(data, stage) : "";
  const p = lastDeployment(e), moving = e && underWay(data, stage);
  let follow = null;
  if (busy && !waiting(data, m.stage) && /^https:\/\//.test(p?.url ?? "")) {
    follow = el("a", "", "Follow the deployment");
    follow.href = p.url;
    follow.append(" ", icon("leaves"));
  }
  const refused = refusal(data, m, stage), requestRefused = refusalNews(e);
  const known = [...refused ? [refused] : [], ...passed(data, m, current), ...look.map(l => finding("alert", l)), ...gaps.length ? [finding("alert", missingProof(m, gaps))] : [],
    ...busy ? [finding(moving ? "running" : "alert", busy, " ", follow)] : [],
    ...requestRefused ? [finding("alert", requestRefused)] : []];
  const verdict = [known.length ? el("ul", "findings", ...known) : null,
    p?.commit === m.to.sha && !waiting(data, m.stage) ? deploymentJobs(p) : null,
    error, m.back && !m.refused && !moving ? el("p", "detail", `The changes stay on ${data.branch.replace(/^origin\//, "")}, so the next release brings back what isn’t reverted there.`) : null, decide(data, m),
    later && !m.back ? el("p", "detail", `What is newer isn’t ready for ${m.stage}: ${later}.`) : null].filter(Boolean);
  const count = plural(m.changes.length, "change");
  return [title, el("p", "candidate", m.to.title), replaced(m, e, current),
    verdict.length ? el("div", "verdict", ...verdict) : null,
    ...(told.length ? [el("h3", "part", "About this hotfix"), ...told.map(f => answersOf(f, told.length > 1))] : []),
    ...(m.changes.length ? [el("div", "brings", el("h3", "part", m.back ? `Takes away ${count}` : count), el("span", "detail", stats(m)),
      m.from && m.from !== m.to.sha ? opens(`${m.from}..${m.to.sha}`, "View all code") : null), ...m.changes.map(c => change(c))] : []),
    others(m, e)];
}

// others leads to earlier versions that are ready too, for when the newest has something that has to
// wait. That is rare, so they are folded. What is older than what runs there is for going back.
function others(m, e) {
  if (m.back || m.from === m.to.sha) return null;
  const between = new Set(m.changes.map(c => c.sha));
  const found = (m.choices ?? []).filter(c => c.sha !== m.to.sha && c.verification === "verified" && (between.has(c.sha) || c.sha === e?.ready && !e.refused));
  if (!found.length) return null;
  const d = more(`others ${m.stage}`, "Release another version instead", ...found.map(c => {
    const b = promotes(el("button", "go", "Review"), m, c.sha, `other ${c.sha}`);
    b.setAttribute("aria-label", `Review ${short(c.sha)} instead`);
    return line("div", { title: c.title, by: short(c.sha), loud: true, end: b }, "candidate-row");
  }));
  d.className = "others";
  return d;
}

// replaced says which commit this is and what ran there before it, and leads to more of those.
function replaced(m, e, current) {
  const done = e?.promotions?.find(p => p.state === "done" && p.ended && p.commit === m.from), when = done ? `eployed ${age(since(done.ended))} ago` : "";
  const says = current ? when && `d${when}` : m.from ? `replaces ${short(m.from)}${when ? `, d${when}` : ""}` : "";
  return el("div", "version-info", el("span", "detail", [short(m.to.sha), says].filter(Boolean).join(" · ")),
    m.back ? rollbackButton(m.stage, "Choose another version") : releasesButton(m.stage), current && canGoBack({ environment: e }) ? rollbackButton(m.stage) : null);
}
