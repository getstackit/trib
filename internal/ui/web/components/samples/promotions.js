// What a promotion would change, and those that were.
import { checks, minutes, named, shaOf } from "./project.js";

// answered is what the preview of a hotfix has if the project asks its maker something.
export function answered(fix) {
  const answers = [{ question: "What did people see?", answer: "Nobody could log in after 14:10." }, { question: "How did you try it?", answer: "Logged in on a copy of production, twice." }];
  return { look: ["This is a hotfix, so it hasn’t been through staging.", ...answers.map(a => `${a.question} Answer by Claude for kimtran, for ${fix.sha.slice(0, 8)}: ${a.answer}`)],
    to: { ...fix, time: minutes(4) }, files: 1, added: 4, cut: 1, proof: [{ name: "test", by: "land" }],
    changes: [{ ...fix, time: minutes(4), made: ["Claude", named.kim], files: ["login/session.go"], added: 4, cut: 1, proof: [{ name: "test", by: "land" }] }],
    hotfixes: [{ ...fix, attested: { person: named.kim, agent: { name: "Claude" }, answers } }] };
}

// manifest is what a promotion to production would change.
export function manifest(data, more) {
  const proof = (test = "commit") => [...checks.slice(0, 2).map(name => ({ name, by: "commit" })), { name: "test", by: test }];
  const change = (c, i) => ({ ...c, made: i ? [c.author] : [c.author, "an agent"], files: ["checkout/basket.go", "checkout/basket_test.go"].slice(i % 2), added: 40 - 9 * i, cut: 6 * i, proof: i === 2 ? [...proof(), { name: "opens", by: "none" }] : proof(i ? "land" : "commit") });
  const { ready, after, running, hooks = [] } = data.stages.find(s => s.name === "production").environment;
  const start = Math.max(0, data.commits.findIndex(c => c.sha === ready));
  const changes = data.commits.slice(start, 5).map(change), to = data.commits[start];
  const current = running === to.sha ? { changes: [], look: [] } : {};
  return { version: 1, stage: "production", after, from: running, to, changes, files: 7, added: 106, cut: 36, verification: "verified",
    proof: [...proof("land"), { name: "soak", by: "run" }, { name: "opens", by: "run" }], look: ["deploy/Dockerfile changed, which says how this is deployed", "Nothing says that 1 change passed the checks.", ...hooks.map(h => `${h.name}${h.advisory ? " (advisory)" : ""} ${h.state} — ${h.reason}`)], ...hooks.length ? { hooks } : {},
    choices: [{ ...to, verification: "verified" }, { ...data.commits[start + 1], verification: "verified" }], ...current, ...more };
}

// reviewed is that for a commit that somebody picked, which can be older than what runs there.
export function reviewed(data, commit) {
  const { running } = data.stages.find(s => s.name === "production").environment, at = data.commits.findIndex(c => c.sha.startsWith(commit)), now = data.commits.findIndex(c => c.sha === running);
  const m = manifest(data);
  if (!commit || at < 0 || at === now) return m;
  return { ...m, to: data.commits[at], ...at > now ? { back: true, look: [], changes: m.changes.slice(0, 2).map((c, i) => ({ ...c, ...data.commits[now + i] })), files: 3, added: 71, cut: 6 } : { changes: m.changes.filter(c => data.commits.findIndex(o => o.sha === c.sha) >= at) } };
}

// released is what went to production: a hotfix and its way back, a failed try, and routine ones.
export function released(data, more) {
  const [a, b, c, d, e, f] = data.commits, fix = { ...a, sha: shaOf(810), title: "Stop login from looping when cookies are blocked", author: named.kim };
  const change = (o, i, more) => ({ ...o, made: i ? [o.author] : [o.author, "an agent"], files: ["checkout/basket.go", "checkout/basket_test.go"].slice(i % 2), added: 40 - 9 * i, cut: 6 * i, proof: [], ...more });
  const release = (n, hours, to, from, more) => ({ id: `p${n}`, commit: to.sha, title: to.title, from: from?.sha ?? "", by: `${named.ann} on the page`, state: "done", time: minutes(hours * 60 + 3), accepted: minutes(hours * 60 + 2), ended: minutes(hours * 60), changes: [], removed: [], ...more });
  return { stage: "production", older: 31, releases: [
    release(7, 3, b, fix, { runs: true, rollout: { parts: ["package", "release"], done: 2, given: { package_version: "2026.12.1", package_digest: "18ff03a7".repeat(8), release_url: "https://deploy.example.com/7" } }, changes: [change(b, 0), change(c, 1, { had: true }), change(d, 2, { gone: `reverted in ${b.sha.slice(0, 8)}` })] }),
    release(6, 5, b, fix, { state: "failed", with: { version: "v1.5.0" }, url: "https://example.com/run", why: "Install failed",
      jobs: [{ name: "Install", worker: "cloud", state: "failed", step: "Verify download", url: "https://example.com/job" },
        { name: "Publish", worker: "cloud", state: "skipped" }], changes: [change(b, 0), change(c, 1)] }),
    release(5, 27, fix, e, { hotfix: true, changes: [change(fix, 1)] }),
    release(4, 28, e, d, { removed: [change(d, 1)] }),
    release(3, 29, d, e, { with: { version: "v1.4.0" }, url: "https://code.example.com/shop/v1.4.0", changes: [change(d, 0)] }),
    release(2, 80, e, e),
    release(1, 81, e, f, { unknown: `${f.sha.slice(0, 8)} isn't in this repository any more` }),
    // What ran before the version that most samples have in production.
    ...data.commits.slice(6, 9).filter((_, i) => i !== 1).map((o, i, all) => release(-i, 100 + 26 * i, o, all[i + 1] ?? o, { changes: [change(o, i)] }))], ...more };
}
