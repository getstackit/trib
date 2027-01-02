// A lot is on its way.
import { minutes, named, short } from "../project.js";
import { fewSessions, manySessions } from "../sessions.js";
import { busy, pull, request } from "../work.js";
import { crew, pool } from "../workers.js";

export default {
  busy: () => busy(),
  approvals: () => busy(d => {
    d.reviews = d.requestChanges = true;
    const title = "Give the page check longer on a slow machine";
    const earlier = request("page@old", title, named.ann, "held", { of: "page", reason: "newer-commits" });
    const held = (branch, title, extra) => {
      const r = request(branch, title, named.ann, "held", { reason: "needs-approval", risk: { level: "high", page_review: true, approval: "trib.yaml needs approval" }, ...extra });
      return { ...r, review: { request: r.sha, branch, commit: r.sha, target: "main", head: d.commits[0].sha, pull: r.aboutPull } };
    };
    d.queue.forge.new_pull_url = "https://forge.example/shop/compare/main...{branch}?title={title}";
    d.queue.branches = [];
    d.queue.requests = [earlier, held("page", title, { agents: [{ name: "assistant", session: "session-1" }], on: earlier.branch, pull: pull(57, title, "review"), aboutPull: 57 }),
      held("deploy/checks", "Check the deployment before sending traffic")];
  }),
  depot: () => busy(d => {
    d.depot = [
      {check: "test", pack: "go", result: "hit", lookup_ms: 200, build_ms: 16000, bytes: 12000000, used: 12884901888, limit: 42949672960, evicted: 4},
      {check: "web", pack: "node", result: "fallback", reason: "unavailable", lookup_ms: 500, build_ms: 12210},
      {check: "test-2", pack: "go", result: "hit", waited: true, lookup_ms: 12000, build_ms: 16000, bytes: 12000000},
      {check: "test-3", pack: "go", result: "miss", reason: "cold", lookup_ms: 23, build_ms: 16000, upload_ms: 181},
      {check: "compile", pack: "go", result: "hit", previous: true, incremental: true, lookup_ms: 173, bytes: 137369, reused_bytes: 25666979, sent_bytes: 151094, upload_ms: 91},
      {check: "bundle", pack: "node", result: "miss", incremental: true, reason: "cold", lookup_ms: 18, sent_bytes: 12546202, upload_ms: 140},
    ].map(({ check, ...build }, i) => ({ check, stage: "fast", time: minutes(2 + i), builds: [build] }));
  }),
  fewSessions, manySessions,
  fourWorkers: () => busy((d, { queue }) => { queue.worker.pool = pool(crew(4)); }),
  manyWorkers: () => busy((d, { queue }) => { queue.worker.pool = pool(crew(16)); }),
  hugeCrew: () => busy((d, { queue }) => { queue.worker.pool = pool(crew(80)); }),
  silent: () => busy((d, { queue }) => { queue.worker = { state: "quiet", updated: minutes(7) }; }),
  unanswered: () => busy((d, { queue }) => { queue.requests[5] = request("mail/queue", "Send mail from a queue, so that a slow provider can’t hold up an order", named.kim, "held", { tries: 3, since: minutes(4), why: `trib couldn’t tell whether this can land in 3 tries on ${short(0)}, so other work goes first: test: no space left on device` }); }),
};
