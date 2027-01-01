// One project, a shop, at a quiet moment, and what to change it with.
import { checks, history, named, random, shaOf, skewed, usual } from "./generated.js";

export * from "./generated.js";
export const ago = seconds => new Date(Date.now() - seconds * 1000).toISOString();
export const minutes = n => ago(n * 60);
let made = 0;
export const sha = () => shaOf(++made);

// cameFrom has the pull requests of a few commits: one that somebody else approved, one that its
// author did, and a stack that was approved as a whole.
export const opened = (number, by, ...approved) => ({ number, by, url: `https://forge.example/shop/pull/${number}`, approved });

const { ann, sam, lee, jo } = named;
const cameFrom = { 1: [opened(28, sam, ann)], 3: [opened(24, lee, lee)], 4: [opened(20, ann), opened(21, ann), opened(22, ann, jo, lee)] };

export const all = (names, state = "passed", more) => names.map(name => ({ name, state, ...more }));
// but has the checks that passed while these still run.
export const but = (...names) => all(checks.filter(name => !names.includes(name)));

// snapshot is a quiet moment: everything passed, and production is a few commits behind.
export function snapshot(change = () => {}) {
  const commits = history().map(({ ago, ...c }, i) => ({ ...c, time: minutes(ago), pulls: cameFrom[i] })), next = random(3);
  made = commits.length;
  const at = i => commits[i].sha;
  const took = (i, by, of) => ({ commit: at(i), by, time: commits[i].time, checks: Object.entries(of).map(([name, seconds]) => ({ name, state: "passed", seconds })) });
  const stage = (name, i, names, timings) => ({ name, state: "passed", behind: i, tagged: at(i), target: at(i), checks: all(names), timings, searches: [], outages: [] });
  const environment = (i, more) => ({ running: at(i), behind: i, ready: "", newer: 0,
    promotions: [{ commit: at(i), state: "done", by: `${ann} on the page`, time: minutes(50), accepted: minutes(49), started: true, ended: minutes(47) }], ...more });
  const fast = stage("fast", 0, checks, [0, 1, 2].map(i => took(i, "land", Object.fromEntries(checks.map(name => [name, skewed(next, usual[name], .1)])))));
  const soak = stage("soak", 0, ["soak"], [0, 2, 5].map(i => took(i, "run", { soak: 220 - 15 * i })));
  const staging = { ...stage("staging", 0, ["opens"], []), environment: environment(0, { after: "soak" }) };
  const production = { ...stage("production", 5, ["opens"], []), environment: environment(5, { after: "staging", deploys: true, ready: at(0), newer: 5 }) };
  const data = { repo: "shop", branch: "origin/main", page: "", promotes: true, mutes: true, test_book: "b1", dials: dials(), commits, stages: [fast, soak, staging, production],
    queue: { worker: { state: "online", checks: [] }, branches: [], requests: [], landed: [], together: 64, forge: { from: "forge", commit_url: "https://forge.example/shop/commit/{commit}" } } };
  change(data, { fast, soak, staging, production, at, queue: data.queue });
  return data;
}

// dials are the measures that trib takes, all in their normal range except for what changes.
export const dials = (change = {}) => Object.entries({ landing: { value: 194, limit: 900 }, wait: { value: 287, limit: 684 }, checks: { value: 206, limit: 342 }, first: { value: 9, of: 10, limit: 7 }, ready: { value: 0, limit: 1800 } })
  .map(([name, d]) => ({ name, ...d, ...change[name] }));

export const checking = (stage, sha, ...running) => Object.assign(stage, { state: "checking", target: sha, checks: running });
export const running = (name, seconds) => ({ name, state: "running", started: ago(seconds), tape: name });
export const failing = (stage, sha, name) => Object.assign(stage, { state: "failed", target: sha, checks: stage.checks.map(c => ({ ...c, state: c.name === name ? "failed" : "passed" })) });
export const back = (stage, i, sha) => Object.assign(stage, { behind: i, tagged: sha });
