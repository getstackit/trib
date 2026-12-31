// Work on its way, with an ordinary moment of it.
import { ago, all, back, checking, checks, minutes, running, sha, snapshot } from "./project.js";
import { pool } from "./workers.js";

// Work on its way. A branch wasn't handed over, and a request was.
export const branch = (name, title, author, more) => ({ name, sha: sha(), title, author, time: minutes(6), state: "active", commits: 2, lines: 80, folders: ["checkout"], ...more });

export const request = (name, title, author, state, more) => ({ branch: name, sha: sha(), title, author, time: minutes(6), since: ago(45), state, lines: 80, folders: ["checkout"], ...more });
export const pull = (number, title, state, ...by) => ({ number, title, url: `https://forge.example/shop/pull/${number}`, state, by, into: "main" });

const drafts = () => [
  branch("search/typos", "Find products despite typos", "ann", { commits: 3, lines: 420, passed: ["format", "vet"], started: minutes(50) }),
  branch("mail/template", "Use one template for all emails", "sam", { lines: 12 }),
  branch("pay/wallet", "Pay with a phone", "kim", { commits: 0, lines: 0, started: minutes(3) }),
  branch("old/theme", "Try a darker theme", "lee", { state: "dormant", time: minutes(3000) })];

const stack = () => [
  request("search/index", "Index products by name", "ann", "waiting", { pull: pull(31, "Index products by name", "approved", "jo") }),
  request("search/box", "Add a search box to the header", "ann", "held", { on: "search/index", why: "pull request #32 waits for an approval", reason: "needs-approval", aboutPull: 32, pull: pull(32, "Add a search box to the header", "review"), since: minutes(40) }),
  request("search/filters", "Filter results by size and color", "ann", "held", { on: "search/box", why: "pull request #33 waits for an approval", reason: "needs-approval", aboutPull: 33, pull: pull(33, "Filter results by size and color", "review"), since: minutes(38) })];

export const failed = more => request("stock/api", "Read stock from the new API", "lee", "returned", { why: "test failed", checks: ["test"], output: "--- FAIL: TestStock (0.31s)\n    stock_test.go:42: got 3, want 4", next: "Run trib explain -only stock/api, fix the branch and resubmit it.", since: minutes(12), ...more });
const conflict = more => request("cart/rows", "Draw the basket as a table", "sam", "returned", { why: "conflicts with main at 0001ab12 in checkout/basket.go", since: minutes(260), ...more });

export const repairs = () => snapshot((d, { queue }) => {
  queue.requests = [
    failed({ repair: { request: sha(), owner: "codex/01a2b3c4-8d59-7cee-9876-e51c31008aaf", until: minutes(-12), available: false } }),
    conflict({ repair: { request: sha(), owner: "kim", until: minutes(30), available: true } }),
    request("docs/setup", "Document the setup", "ann", "returned", { why: "links failed", checks: ["links"], repair: { request: sha(), available: true } }),
  ];
});

export const toReview = () => [branch("pay/errors", "Explain declined cards", "lee", { time: minutes(130), pull: pull(27, "Explain declined cards", "changed", "jo") }),
  branch("docs/api", "Describe the stock API", "kim", { time: minutes(20), pull: pull(35, "Describe the stock API", "review") })];

export const first = { by: "Jonathan", why: "customers can’t pay", time: minutes(2) };
const session = (person, n) => ({ name: n ? "claude-code" : "codex", session: `01a2b3c4-${person}-00${n}f7e` });

// busy is an ordinary moment with work in every stretch of the river.
export const busy = change => snapshot((d, o) => {
  const { soak, production, queue: q, at } = o;
  back(soak, 3, at(3));
  checking(soak, at(0), running("soak", 74));
  Object.assign(production.environment, { ready: "", newer: 0 });
  q.branches = [...drafts(), branch("search/recent", "Remember recent searches", "ann", { on: "search/filters" }),
    branch("fix/login", "Let people log in again", "kim", { hotfix: "production", commits: 1, lines: 20 })];
  q.requests = [request("cart/total", "Round totals in the cart", "sam", "checking"), request("fix/double", "Don’t charge twice", "kim", "waiting", { first, passed: checks, lines: 14 }),
    ...stack(), request("mail/queue", "Send mail from a queue", "kim", "waiting", { lines: 900, passed: ["format"] }), failed(), conflict()];
  q.worker.checks = [...all(["format", "vet"]), running("test", 40)];
  q.worker.pool = pool();
  // Most of it is by agents, and some of them did several things.
  [...q.requests, ...q.branches, ...d.commits].forEach((w, i) => { if (i % 5 !== 3) w.agents = [session(w.author, i % 3)]; });
  [...q.requests, ...q.branches].forEach((w, i) => { w.folders = [["checkout"], ["src/main/java/com/acme/search"], ["checkout", "mail"], ["stock"]][i % 4]; });
  change?.(d, o);
});

// An active check and a moving stage keep both clocks running. Every fifth
// item is a draft, and one in ten starts a two-branch stack.
export const workload = count => busy((_, { queue }) => {
  queue.requests = queue.requests.slice(0, 1);
  queue.branches = [];
  for (let i = 1; i < count; i++) {
    const name = "item/" + i, title = "Catalog item " + (i % 2 ? "blue " : "green ") + i, author = "author" + i % 8;
    if (i % 5 === 0) queue.branches.push(branch(name, title, author));
    else queue.requests.push(request(name, title, author, "waiting", { on: i % 10 === 2 ? "item/" + (i - 1) : "" }));
  }
});
