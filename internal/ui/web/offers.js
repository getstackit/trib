// Which versions could go to each environment and what holds the others back.
import { going, lastDeployment, refusalNews, underWay } from "./deployment.js";
import { skipped, waitingFixes } from "./hotfixes.js";
import { lanesOf } from "./lanes.js";
import { list, plural, short } from "./words.js";

const trouble = { failed: " (failed)", stuck: " (can’t be checked)", quiet: " (gone quiet)" };

// held says what the commits wait for that can't go to a stage yet, or nothing if there are none.
export function held(data, s) {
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

const verdicts = { pending: "waiting", unanswered: "waiting", checking: "running" };

// needsOf lists what has to agree before the newest version can go to a stage, and how far each has got.
export const needsOf = e => !e?.ready ? [] : (e.hooks ?? []).filter(h => !h.advisory)
  .flatMap(h => h.needs?.length ? h.needs : [{ name: h.name, state: verdicts[h.state] ?? h.state, reason: h.reason }]);

// lacking says why the newest commit that passed can't replace what a stage runs, because that
// has a hotfix which the commit lacks, and what to wait for. It says nothing if it can.
export function lacking(data, s) {
  const e = s.environment, main = data.branch.replace(/^origin\//, ""), place = sha => data.commits.findIndex(c => c.sha === sha), ready = place(e?.ready);
  // A commit that isn't in the report is older than all that are.
  const older = (a, b) => b < 0 || a >= 0 && a < b;
  const fix = e?.ready && e.hotfix?.fixes.find(f => f.live && !(f.in && (f.in === e.ready || older(ready, place(f.in)))));
  // Trib says so too, for reasons that this doesn't know.
  const open = e?.refused ? needsOf(e).filter(n => n.state !== "passed") : [];
  if (!fix && open.length) return { why: `${short(e.ready)} passed ${e.after}, but still needs ${list(open.map(n => `${/^An? /.test(n.name) ? n.name[0].toLowerCase() + n.name.slice(1) : n.name}${n.state === "waiting" ? "" : ` (${n.state})`}`))}.`, wait: "", needs: true };
  if (!fix) return e?.ready && e.refused ? { why: `${short(e.ready)} passed ${e.after}, but ${e.refused}.`, wait: "" } : null;
  const why = `${short(e.ready)} passed ${e.after}, but it doesn’t have the hotfix “${fix.title}” that ${s.name} runs. Promoting it would take that out again.`;
  if (!fix.in) return { why, wait: e.hotfix.merge?.state === "returned" ? `The hotfix has to get into ${main} first, and trib couldn’t merge it.` : `Wait until the hotfix is in ${main} and has passed ${e.after}.` };
  const at = place(fix.in), next = data.stages.find(o => o.behind > at), lane = next && lanesOf(data).find(l => l.key === `next ${next.name}` && l.to <= at);
  return { why, wait: `Wait for ${short(data.commits[lane ? lane.to : at].sha)}, which has it${lane ? ` (${lane.note})` : next ? ` and still has to pass ${next.name}` : ""}.` };
}

// offers says what could be promoted to each destination, where it comes from,
// and why the rest can't. The default list puts the final destination first, like Releases.
// With an explicit list of stages, return one choice per stage in the supplied order.
export function offers(data, stages = data.stages.filter(s => s.environment?.deploys && !s.environment.automatic).reverse()) {
  const main = data.branch.replace(/^origin\//, ""), place = sha => data.commits.findIndex(c => c.sha === sha);
  return stages.map(s => {
    const e = s.environment, busy = underWay(data, s), fixes = waitingFixes(s), from = [], ready = place(e.ready);
    if (fixes.length && !busy) from.push({ name: "hotfix", hotfix: true, commit: fixes[0].sha, title: fixes[0].title,
      note: [fixes.length > 1 ? `the newest of ${fixes.length}` : "", `goes on top of what ${s.name} runs`, skipped(fixes)].filter(Boolean).join(" · ") });
    const lacks = busy ? null : lacking(data, s);
    if (e.ready && !busy && !lacks) {
      const has = fixes.length && fixes.every(f => f.in && ready >= 0 && place(f.in) >= ready);
      from.push({ name: main, commit: e.ready, title: data.commits[ready]?.title ?? short(e.ready),
        note: [e.newer ? plural(e.newer) : "", `passed ${e.after}`, has ? `has the ${fixes.length > 1 ? "hotfixes" : "hotfix"} too` : ""].filter(Boolean).join(" · ") });
    }
    const news = going(data, s), refused = refusalNews(e), checked = from.length ? e.hotfix?.requests?.filter(r => r.state === "checking") ?? [] : [];
    // It goes on top of what runs there, so that had better not change now.
    const caution = checked.length ? `The hotfix “${checked[0].title}” is being checked on top of what ${s.name} runs now. If you promote something else first, it has to start over.` : "";
    // The latest version can still be waiting for work to land through it.
    const current = Boolean(e.running) && e.running === data.commits[0]?.sha && ["passed", "waiting"].includes(s.state)
      && !e.strays?.length && !e.ready && !fixes.length && !news && !refused && !busy;
    const rest = lacks ? `${lacks.why} ${lacks.wait}`.trim() : held(data, s) || (!from.length && e.same ? "No deployment needed." : "");
    return { stage: s.name, needs: Boolean(lacks?.needs), runs: e.running, current, moving: Boolean(busy), from, news, refused, caution, bad: !busy && lastDeployment(e)?.state === "failed",
      rest: busy || current ? "" : rest };
  });
}
