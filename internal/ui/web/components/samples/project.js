// One project, a shop, at a quiet moment, and what to change it with.
export const ago = seconds => new Date(Date.now() - seconds * 1000).toISOString();
export const minutes = n => ago(n * 60);
let made = 0;
export const sha = () => (++made).toString(16).padStart(4, "0").repeat(10);

// cameFrom has the pull requests of a few commits: one that somebody else approved, one that its
// author did, and a stack that was approved as a whole.
export const opened = (number, by, ...approved) => ({ number, by, url: `https://forge.example/shop/pull/${number}`, approved });

const cameFrom = { 1: [opened(28, "sam", "ann")], 3: [opened(24, "lee", "lee")], 4: [opened(20, "ann"), opened(21, "ann"), opened(22, "ann", "jo", "lee")] };

export const titles = ["Show delivery dates in the basket", "Cache the price list", "Say which card was declined", "Sort search results by price",
  "Load product photos later", "Keep the basket for a week", "Send receipts as plain text too", "Check addresses before paying", "Round totals the same way everywhere",
  "Remove the old checkout", "Let people change their email", "Count views of each product", "Describe the orders API", "Move prices to their own table"];

export const people = ["ann", "sam", "kim", "lee"];
export const checks = ["format", "vet", "test"];
export const all = (names, state = "passed", more) => names.map(name => ({ name, state, ...more }));

// snapshot is a quiet moment: everything passed, and production is a few commits behind.
export function snapshot(change = () => {}) {
  made = 0;
  const commits = titles.map((title, i) => ({ sha: sha(), title, author: people[i % 4], time: minutes(9 + i * 26), waited: 150 + 40 * i, together: 1, pulls: cameFrom[i] }));
  const at = i => commits[i].sha;
  const took = (i, by, of) => ({ commit: at(i), by, time: commits[i].time, checks: Object.entries(of).map(([name, seconds]) => ({ name, state: "passed", seconds })) });
  const stage = (name, i, names, timings) => ({ name, state: "passed", behind: i, tagged: at(i), target: at(i), checks: all(names), timings, searches: [], outages: [] });
  const environment = (i, more) => ({ running: at(i), behind: i, ready: "", newer: 0,
    promotions: [{ commit: at(i), state: "done", by: "ann on the page", time: minutes(190), accepted: minutes(189), started: true, ended: minutes(187) }], ...more });
  const fast = stage("fast", 0, checks, [0, 1, 2].map(i => took(i, "land", { test: 101 + 9 * i, vet: 12, format: 1.2 })));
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
