// Approval belongs to one submission. A live update must never retarget the confirmation.
import { below } from "./address.js";
import { folderName, followBranch, more, previous, sessionName } from "./lists.js";
import { checksText } from "./parts/checks.js";
import { dot, line } from "./parts/line.js";
import { commit, opens } from "./parts/commit.js";
import { icon } from "./parts/icon.js";
import { standing } from "./work.js";
import { age, el, isWeb, plural, sentence, short, since } from "./words.js";

let deciding = {};

function button(label, what, about) {
  const iconName = { approve: "passed", confirm: "passed", changes: "returned" }[what];
  const b = Object.assign(el("button", what === "approve" || what === "confirm" ? "go" : "fold", iconName ? icon(iconName) : null, label), { type: "button" });
  Object.assign(b.dataset, { do: what, about, key: `${what} ${about}` });
  return b;
}

export async function act({ do: what, about }, typed, changed) {
  if (what === "cancel") deciding = {};
  if (what === "approve") deciding = { about, confirm: true };
  if (what === "changes") {
    deciding = { about, changes: true };
    changed();
    globalThis.document?.querySelector(".to-review textarea")?.focus();
    return;
  }
  const request = what === "send" && deciding.changes;
  if ((request || (what === "confirm" && deciding.confirm)) && deciding.about === about && !deciding.sending && !deciding.sent) {
    const feedback = request ? typed?.trim() : "";
    if (request && !feedback) {
      deciding.error = "Describe what needs to change.";
      return changed();
    }
    const decision = deciding = { about, changes: request, feedback, sending: true };
    changed();
    try {
      const body = request ? JSON.stringify({ ...JSON.parse(about), feedback }) : about;
      const response = await fetch(below(request ? "request-changes" : "approve"), { method: "POST", headers: { "Content-Type": "application/json" }, body });
      if (!response.ok) throw new Error((await response.text()).trim() || response.status);
      decision.sent = Date.now();
    } catch (err) {
      decision.error = err.message;
    }
    decision.sending = false;
  }
  changed();
}

function feedbackForm(p, current, about) {
  const field = Object.assign(el("textarea", "typed"), { required: true, maxLength: 500, rows: 3, value: current.feedback ?? "" });
  field.dataset.key = `feedback ${about}`;
  const question = el("label", "question", `What needs to change in ${short(p.sha)}?`, field);
  const send = Object.assign(el("button", "go", icon("returned"), "Send back"), { type: "submit" });
  const form = el("form", "decide feedback", question,
    el("p", "detail", "This blocks the commit. Anyone who can view this project can read your feedback."),
    current.error ? el("p", "why", current.error) : null, send, button("Cancel", "cancel", about));
  Object.assign(form.dataset, { do: "send", about });
  return form;
}

// The forge creates the PR under the writer's account and associates it by branch.
export function compare(data, p) {
  const forge = data.queue.forge, form = forge?.new_pull_url;
  if (!isWeb(form) || !form.includes("{branch}") || forge.error || !p.handed || p.of || p.pull) return "";
  const branch = p.name.split("/").map(encodeURIComponent).join("/");
  return form.replaceAll("{branch}", branch).replaceAll("{title}", encodeURIComponent(p.title));
}

function actions(data, p) {
  const { person, looks } = document.documentElement.dataset;
  const target = p.review, about = JSON.stringify(target);
  const writer = person && looks === undefined;
  const pending = target && data.reviewing?.find(a => a.request === target.request && a.head === target.head && a.commit === target.commit && a.pull === target.pull);
  const current = target && deciding.about === about ? deciding : {};
  if (pending) {
    const message = pending.feedback ? `${pending.by} requested changes.` : `Approved by ${pending.by}.`;
    return el("p", "detail", `${message} Waiting for the watcher.`);
  }
  if (current.sending || Date.now() - current.sent < 30000) {
    const message = current.changes ? ["Sending feedback…", "Feedback sent. Waiting for the watcher."] : ["Sending approval…", "Approval sent."];
    return el("p", "detail", message[current.sending ? 0 : 1]);
  }
  const canReview = writer && data.reviews && target;
  if (current.changes && canReview && data.requestChanges) return feedbackForm(p, current, about);
  if (current.confirm && canReview) {
    return el("div", "decide", el("p", "question", `Allow ${short(p.sha)} on ${p.name} to land on ${target.target} once checks pass?`),
      button(`Approve ${short(p.sha)}`, "confirm", about), button("Cancel", "cancel", about));
  }
  const url = p.pull?.url || (writer && compare(data, p));
  const code = p.sha ? opens(p.name, [icon("code"), "View code"]) : null;
  const link = isWeb(url) ? Object.assign(el("a", "fold", icon("pull"), p.pull ? `PR #${p.pull.number}` : "Open a pull request", " ", icon("leaves")), { href: url }) : null;
  return el("div", "decide", current.error ? el("p", "why", current.error) : null,
    code, link, canReview && data.requestChanges ? button("Request changes", "changes", about) : null,
    canReview ? button("Approve in TRIB", "approve", about) : null);
}

function details(p, by, stack) {
  const meta = el("span", "review-meta", p.author,
    p.sha ? el("span", "revision", icon("commit"), commit(p.sha, p.url)) : null, by ? el("span", "", by) : null);
  const summary = line("summary", { sign: dot("review"), title: p.title, by: [meta],
    end: el("span", "time", age(since(p.at)).replace("under ", "<"), icon("down")), loud: true });
  summary.dataset.work = p.name;
  const fact = (label, ...value) => el("div", "review-fact", el("dt", "detail", label), el("dd", "", ...value));
  const risk = p.risk;
  const testing = [checksText(p), risk?.checks?.length ? `Also requires ${risk.checks.join(", ")}` : "", risk?.alone ? "tested by itself" : ""].filter(Boolean);
  const branch = el("div", "review-branch", el("code", "", icon("branch"), p.name), followBranch(p));
  const panel = el("dl", "review-facts",
    fact("Branch", branch),
    p.person && p.person !== p.author ? fact("For", p.person) : null,
    p.on ? fact("Builds on", p.on) : null,
    p.folders?.length ? fact("Changes", p.lines ? `${plural(p.lines, "line")} in ` : "", p.folders.map(folderName).join(", ")) : null,
    risk ? fact("Risk", [risk.level && sentence(risk.level), !risk.page_review && risk.reason].filter(Boolean).join(" · ")) : null,
    testing.length ? fact("Checks", testing.join(" · ")) : null,
    p.evidence ? fact("Evidence", p.passed.map(name => `${name} @ ${short(p.evidence[name])}`).join(", ")) : null,
    p.unproven?.length ? fact("Needs checks", p.unproven.join(", ")) : null,
    p.first?.why ? fact("Priority", p.first.why) : null,
    p.next && !p.review ? fact("Next step", p.next) : null);
  const sessions = p.agents?.length ? more(`agents ${p.name}`, plural(p.agents.length, "agent session"),
    ...p.agents.map(agent => el("p", "detail", sessionName(agent)))) : null;
  const row = more(`piece ${p.name}`, summary, panel,
    p.earlier?.length || stack || sessions ? el("div", "review-links", previous(p), stack, sessions) : null);
  row.className = "piece";
  return row;
}

export function review(data, p) {
  const group = p.group, at = group?.indexOf(p);
  const by = group ? `Step ${at + 1} of ${group.length}` : "";
  const stack = group && more(`context ${p.name}`, "Stack details", ...group.map((o, i) =>
    el("p", "detail", `${i + 1}. ${o.title} · ${standing(o)}`)));
  const moving = group?.slice(0, at).filter(o => ["checking", "ready"].includes(o.state)).length;
  const blocked = p.above.filter(o => o.handed && o.state === "held").length;
  const progress = [moving ? `${plural(moving, "earlier change")} can land now` : "", blocked ? `${plural(blocked, "dependent change")} waiting` : ""].filter(Boolean).join(" · ");
  const why = (p.risk?.page_review ? p.risk.approval : p.why) || (p.pull?.state === "changed" ? "New commits need another approval" : "");
  return el("section", "to-review", details(p, by, stack),
    el("div", "review-body", why ? el("p", "decision", icon("review"), el("span", "", why)) : null,
      actions(data, p)), progress ? el("p", "detail review-progress", progress) : null);
}
