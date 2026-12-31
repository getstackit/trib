// Draws the branch below the river like git log with its tags: a line for each commit that a
// stage is at, with all stages that are there, and what is between them.
import { baseOf, hotfixesOf, runsHotfix } from "./hotfixes.js";
import { lanesOf } from "./lanes.js";
import { underWay } from "./deployment.js";
import { lacking } from "./offers.js";
import { isLive, levelOf, pathTo } from "./path.js";
import { failing, gateOf, openQuarantine, outage, quarantineOf, troubled } from "./rows.js";
import { clock, el, personOf, placeName, plural } from "./words.js";

// More commits than this between two stages fold up, except for the newest few.
const unfolded = 4, newest = 2;
// So many that are being triaged stay unfolded.
const suspected = 8;

const doing = { stuck: "can’t be checked", quiet: "gone quiet" };

// logOf lists the lines, newest first. A line has labels if a stage is there. Level is the
// last stage that its commit has passed, or -1. Water is "bad" where the branch is broken.
// Say is what being there means, for people who don't know the stages.
// Labels with a next are where a stage is on its way to, as in lanes.js.
// What stands out is the commits of picked, or else those of the person me.
export function logOf(data, me, picked) {
  const { commits, stages } = data, gate = gateOf(data), lanes = lanesOf(data), lines = [], at = new Map(), unknown = [];
  const label = (i, l) => at.set(i, [...at.get(i) ?? [], l]);
  const broken = gate && (gate.state === "failed" || outage(gate) != null && gate.behind > 0);
  const failed = s => `${(failing(s).length ? failing(s) : outage(s)?.checks ?? []).join(", ") || s.name} failed`;
  label(0, { key: "main", name: data.branch.replace(/^origin\//, ""), level: 0, bad: broken || gate && troubled(gate),
    note: !gate ? "" : broken ? failed(gate) : ["stuck", "quiet"].includes(gate.state) ? doing[gate.state] : !gate.tagged ? "nothing has passed yet"
      : gate.behind && !lanes.some(l => l.gate) ? `${plural(gate.behind)} to check` : "" });
  stages.forEach((s, level) => {
    const e = s.environment, is = { key: `stage ${s.name}`, name: s.name, level, environment: Boolean(e), live: isLive(stages, level), bad: troubled(s) }, lane = lanes.find(l => l.key === `next ${s.name}`), triage = lanes.find(l => l.key === `triage ${s.name}`);
    // How it is going is said where it is going.
    const next = lane && { ...is, key: `next ${s.name}`, show: is.key, next: lane.how, bad: ["failed", "triage"].includes(lane.how), note: lane.note };
    if (triage) label(triage.to, { ...is, key: triage.key, show: s.name === gate?.name ? "main" : is.key, name: placeName("recovery"), next: "triage", bad: true, note: triage.note });
    if (s.name === gate?.name) {
      // While they are together, the branch speaks for it.
      if (gate.tagged && gate.behind) label(gate.behind, { ...is, key: "gate", show: "main", bad: false });
      if (lane && !broken) label(lane.to, { ...next, show: "main" });
      return;
    }
    const news = s.state === "failed" ? failed(s) : doing[s.state];
    if (lane?.here) {
      if (lane.from != null) at.set(lane.from, at.get(lane.from) ?? []);
      label(lane.to, next);
      return;
    }
    if (lane) label(lane.to, next);
    if (e && runsHotfix(s)) return; // that is beside the branch
    if (e ? e.running : s.tagged) label(e ? e.behind : s.behind, { ...is, ...lane ? { bad: s.clean?.failed?.length > 0 } : { note: news && `${s.name}: ${news}` } });
    else if (lane) return;
    else unknown.push({ ...is, note: `${s.name} ${e ? "isn’t known to run anything" : "has passed nothing yet"}` });
  });
  // Where each environment parts from the branch. Hotfixes on top of that come and go.
  const homes = stages.filter(s => s.environment?.running).map(s => ({ name: s.name, at: baseOf(data, s), same: data.commits.findIndex(c => c.sha === s.environment.same),
    from: pathTo(stages, s.name).findLast(o => o.environment?.running)?.name }));
  const say = (i, labels) => {
    const here = homes.filter(h => labels.some(l => l.key === `stage ${h.name}`)).at(-1);
    if (!here && !labels.some(l => l.key === "main")) return "";
    // Some commits change nothing there, such as one that brings a hotfix that it runs already.
    const from = h => h.same >= 0 ? Math.min(h.same, h.at) : h.at;
    // Several can come next, and the one that lacks most is named.
    const next = homes.filter(h => h.from === here?.name).sort((a, b) => from(b) - from(a))[0];
    if (!next) return "";
    return from(next) > i ? `${from(next) - i} ahead of ${next.name}` : next.at > i ? `nothing new for ${next.name}` : "";
  };
  const level = i => levelOf(stages, i);
  const water = i => !gate || i >= gate.behind ? "" : broken ? "bad" : "";
  const fixes = hotfixesOf(data), place = sha => commits.findIndex(c => c.sha === sha);
  for (const h of fixes) {
    at.set(h.base, at.get(h.base) ?? []);
    for (const f of h.fixes) if (f.in && place(f.in) >= 0) at.set(place(f.in), at.get(place(f.in)) ?? []);
  }
  const owns = c => picked ? picked.includes(c) : Boolean(me) && personOf(c) === me;
  const mine = (from, to) => {
    const n = commits.slice(from, to + 1).filter(owns).length;
    return n ? `, ${n} ${picked ? "of this session" : `by ${me}`}` : "";
  };
  // What is being triaged is about each commit, so those don't fold up.
  const suspects = new Map(lanes.flatMap(l => l.triage && l.triage.all.length <= suspected ? l.triage.all.map(i => [i, i === l.triage.trying ? "trying" : l.triage.left.includes(i) ? "maybe" : "cleared"]) : []));
  const places = [...at.keys()].sort((a, b) => a - b), quarantine = openQuarantine(data);
  const left = quarantine ? quarantine.suspects.length : quarantineOf(data)?.out?.length ?? 0;
  places.forEach((i, n) => {
    for (const h of fixes.filter(h => h.base === i)) h.fixes.forEach(f => {
      const s = stages[h.level], show = `stage ${h.stage}`, lacks = f.runs && !underWay(data, s) && lacking(data, s);
      lines.push({ key: `hotfix ${f.sha}`, side: true, fix: f, line: h, title: f.title, show, say: f.runs || f.pending || !s.environment.running ? "" : f.live ? `also on ${h.stage}` : "", labels: [
        ...f.runs ? [{ key: show, name: h.stage, level: h.level, live: isLive(stages, h.level), bad: troubled(s), note: s.state === "failed" ? failed(s) : doing[s.state] ? `${s.name}: ${doing[s.state]}` : lacks?.wait ? `${s.environment.after}’s version doesn’t have this hotfix, so it can’t go to ${s.name} yet` : "" }] : [],
        { key: `fix ${f.sha}`, show, name: "hotfix", hotfix: true, bad: f.bad, note: [f.runs ? `on top of ${data.branch.replace(/^origin\//, "")} from ${clock(commits[h.base]?.time ?? 0)}` : "", f.note].filter(Boolean).join(" · ") }] });
    });
    lines.push({ key: `at ${i}`, brought: fixes.some(h => h.fixes.some(f => f.in && place(f.in) === i)), fixes: commits[i]?.hotfixes, labels: at.get(i).length ? at.get(i) : undefined, sha: commits[i]?.sha, title: commits[i]?.title ?? "", from: i, to: i, say: say(i, at.get(i)), level: level(i), water: water(i) });
    if (!i && left) lines.push({ key: "quarantine", side: true, labels: [{ key: "quarantine", name: `${left} in quarantine`, bad: true, note: quarantine ? "being sorted out" : "to be fixed" }], level: level(0), water: water(0) });
    const between = (places[n + 1] ?? i + 1) - i - 1, last = Math.max(0, ...[...suspects.keys()].filter(j => j < (places[n + 1] ?? i + 1))) - i, show = between > unfolded ? Math.max(newest, last) : between;
    for (let j = i + 1; j <= i + show; j++) lines.push({ key: `commit ${j}`, fixes: commits[j]?.hotfixes, sha: commits[j]?.sha, from: j, to: j, title: commits[j]?.title ?? "", level: level(j), water: water(j) });
    if (between > show) lines.push({ key: `more ${i}`, more: true, from: i + show + 1, to: i + between, title: `${between - show} more commits${mine(i + show + 1, i + between)}`, level: level(i + show + 1), water: water(i + show + 1) });
  });
  for (const l of lines) if (!l.more && !l.side) l.suspect = suspects.get(l.from);
  for (const l of lines) l.mine = !l.more && Boolean(commits[l.from] ?? l.fix) && owns(commits[l.from] ?? l.fix);
  if (unknown.length) lines.push({ key: "nowhere", labels: unknown, title: "", nowhere: true });
  return lines;
}

const keysOf = line => [...(line.labels ?? []).map(l => l.key.startsWith("next ") && l.show !== "main" ? l.show : l.key), line.sha ? `commit ${line.sha}` : ""];

// shows says whether something in the log can be chosen by this key.
export const shows = (lines, key) => key !== "" && key !== "gate" && lines.some(l => keysOf(l).includes(key));

// between is what is left free from one label to the next.
const between = 4;

// foldLabels returns the labels that a line has no room for in one row. Stages that nothing
// runs go first, then the first environments, as what got further has been there too. Then all but
// one of what people use go, if that is several apps. What people look for always stays: the branch,
// what is broken, and what they picked.
export function foldLabels(labels, wide, room, chosen) {
  const here = labels.filter(l => !l.next && l.key !== "quarantine"), out = [];
  const width = () => here.filter(l => !out.includes(l)).reduce((sum, l) => sum + between + wide(l.name), -between) + (out.length ? between + wide(`+ ${out.length}`) : 0);
  const free = here.filter(l => !["main", "gate"].includes(l.key) && !l.bad && !l.hotfix && l.key !== chosen), way = free.filter(l => !l.live);
  const live = free.filter(l => l.live && l !== here.find(o => o.live));
  for (const l of [...way.filter(l => !l.environment), ...way.filter(l => l.environment), ...live.reverse()]) {
    if (width() <= room) break;
    out.push(l);
  }
  return here.filter(l => out.includes(l));
}

// rowsOf says how many rows the labels take of what is at a commit already.
export function rowsOf(line) {
  const n = line.labels.filter(l => !l.next && l.key !== "quarantine").length;
  return line.all ? n + 1 : Math.min(1, n);
}

// A clock tick can change the duration on a stage label and in the
// sentence below it. Keep those two descriptions in step.
function notesOf(line) {
  const labels = line.labels ?? [], bad = labels.some(l => l.bad);
  const notes = labels.map(l => l.note).filter(Boolean);
  return {
    detail: labels.length ? [line.say, ...bad ? [] : notes].filter(Boolean).join(" · ") : "",
    trouble: bad ? notes.join(" · ") : "",
  };
}

// Only the words can change between snapshots. If a line wraps, the
// caller needs to measure the river again before positioning its dots.
export function refreshLog(lines, log, plan) {
  const changed = [];
  for (const [i, line] of log.entries()) {
    if (!line.labels?.some(l => l.next === "moving")) continue;
    const row = lines.children[i], { detail, trouble } = notesOf(line);
    for (const label of row.querySelectorAll("[data-lane]")) {
      const lane = plan.lanes[label.dataset.lane];
      const note = line.labels.find(l => l.key === lane.key).note;
      if (label.getAttribute("aria-label") !== note) label.setAttribute("aria-label", note);
    }
    const text = trouble || detail, duration = row.querySelector("[data-duration]");
    if (!duration) return true;
    if (duration.textContent === text) continue;
    duration.textContent = text;
    changed.push(i);
  }
  return changed.some(i => lines.children[i].offsetHeight !== plan.log[i].height);
}

// logLine draws one. Choosing a label shows what happened there, and the rest of the line
// is about its commit. Spotted is whether an event points here. The label of a stage that is
// on its way is at the end of its line, one of lanes. The others are in a row left of the
// branch, or below each other once somebody asked for all.
export function logLine(line, chosen, spotted, lanes) {
  const label = l => {
    const b = el("button", `label${l.live ? " live" : ""}${l.hotfix ? " hotfix" : ""}${l.bad ? " bad" : ""}${l.next ? ` next ${l.next}` : ""}`, el("b", "", l.name));
    b.type = "button";
    b.dataset.key = `label ${l.key}`;
    b.dataset.show = l.show ?? l.key;
    b.setAttribute("aria-pressed", String((l.next && l.show !== "main" ? l.show : l.key) === chosen));
    if (l.next) {
      const at = lanes.findIndex(o => l.key === o.key);
      b.setAttribute("aria-label", l.note);
      b.dataset.lane = at;
      b.style.setProperty("--out", lanes[at].out);
      b.style.setProperty("--down", lanes[at].down);
    }
    return b;
  };
  const labels = (line.labels ?? []).map(l => [l, label(l)]), beside = labels.filter(([l]) => l.key !== "quarantine");
  const { detail, trouble } = notesOf(line);
  const note = detail ? el("span", "detail", detail) : null;
  const warning = trouble ? el("span", "detail note bad", trouble) : null;
  if (line.labels?.some(l => l.next === "moving") && (warning || note)) (warning || note).dataset.duration = "";
  const folded = line.folded ?? [], here = beside.filter(([l]) => !l.next && !folded.includes(l)).map(([, b]) => b), next = beside.filter(([l]) => l.next).map(([, b]) => b);
  if (folded.length || line.all) here.push(rest(folded));
  const node = el("div", `commit${labels.length ? " at" : ""}${keysOf(line).includes(chosen) ? " chosen" : ""}${spotted ? " spotted" : ""}${line.mine ? " mine" : ""}${line.suspect ? ` ${line.suspect}` : ""}`,
    beside.length ? el("span", "tags", here.length ? el("span", `here${line.all ? " all" : ""}`, ...here) : null, ...next) : null,
    ...labels.filter(l => !beside.includes(l)).map(([, b]) => b),
    line.title ? title(line) : null,
    (line.suspect === "trying" || line.suspect === "cleared" && !line.labels) ? el("span", `detail ${line.suspect}`, line.suspect === "trying" ? "being tested" : "ruled out") : null,
    line.brought ? el("span", "detail hotfix", "has the hotfix") : null,
    note, warning);
  if (labels.length) node.style.setProperty("--rows", Math.max(1, rowsOf(line) + next.length));
  node.dataset.show = line.show ? line.show : line.sha ? `commit ${line.sha}` : labels.length ? labels[0][0].show ?? labels[0][0].key : "main";
  return node;
}

// rest is the button for the labels that a row has no room for, or to put them back.
function rest(folded) {
  const b = el("button", "label rest", el("b", "", folded.length ? `+ ${folded.length}` : "fewer"));
  b.type = "button";
  b.dataset.key = b.dataset.labels = "labels";
  b.title = folded.map(l => l.name).join(", ");
  b.setAttribute("aria-label", folded.length ? `Also here: ${b.title}` : "Fewer labels");
  return b;
}

function title(line) {
  const b = el("button", "title", line.title);
  b.type = "button";
  b.dataset.key = `title ${line.key}`;
  return b;
}
