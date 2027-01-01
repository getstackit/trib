// Work on its way, with an ordinary moment of it.
import { ago, back, but, checking, checks, minutes, named, running, session, sha, shaOf, short, snapshot } from "./project.js";
import { pool } from "./workers.js";

// Work on its way. A branch wasn't handed over, and a request was.
export const branch = (name, title, author, more) => ({ name, sha: sha(), title, author, time: minutes(6), state: "active", commits: 2, lines: 80, folders: ["checkout"], ...more });

export const request = (name, title, author, state, more) => ({ branch: name, sha: sha(), title, author, time: minutes(6), since: ago(45), state, lines: 80, folders: ["checkout"], ...more });
export const pull = (number, title, state, ...by) => ({ number, title, url: `https://forge.example/shop/pull/${number}`, state, by, into: "main" });

const drafts = () => [
  branch("search/typos", "Find products despite typos", named.ann, { commits: 3, lines: 420, passed: ["format", "vet", "lint", "types"], started: minutes(50) }),
  branch("mail/template", "Use one template for all emails", named.sam, { lines: 12 }),
  branch("pay/wallet", "Pay with a phone, in the app and in the browser", named.kim, { commits: 0, lines: 0, started: minutes(3) }),
  branch("old/theme", "Try a darker theme", named.lee, { state: "dormant", time: minutes(3000) })];

const stack = () => [
  request("search/index", "Index products by name, brand and the words that people search for", named.ann, "waiting", { pull: pull(31, "Index products by name, brand and the words that people search for", "approved", named.jo) }),
  request("search/box", "Add a search box to the header of every page", named.ann, "held", { on: "search/index", why: "pull request #32 waits for an approval", reason: "needs-approval", aboutPull: 32, pull: pull(32, "Add a search box to the header of every page", "review"), since: minutes(40) }),
  request("search/filters", "Filter results by size, color and what is in stock", named.ann, "held", { on: "search/box", why: "pull request #33 waits for an approval", reason: "needs-approval", aboutPull: 33, pull: pull(33, "Filter results by size, color and what is in stock", "review"), since: minutes(38) })];

export const failed = more => request("stock/api", "Read stock from the warehouse API instead of the nightly import", named.lee, "returned", { why: "test failed", checks: ["test"], output: "--- FAIL: TestStock (0.31s)\n    stock_test.go:42: got 3, want 4", next: "Run trib explain -only stock/api, fix the branch and resubmit it.", since: minutes(12), ...more });
const conflict = more => request("cart/rows", "Draw the basket as a table that screen readers can read out", named.sam, "returned", { why: `conflicts with main at ${short(5)} in checkout/basket.go`, since: minutes(260), ...more });

export const repairs = () => snapshot((d, { queue }) => {
  queue.requests = [
    failed({ repair: { request: sha(), owner: "codex/01a2b3c4-8d59-7cee-9876-e51c31008aaf", until: minutes(-12), available: false } }),
    conflict({ repair: { request: sha(), owner: named.kim, until: minutes(30), available: true } }),
    request("docs/setup", "Document the setup", named.ann, "returned", { why: "links failed", checks: ["links"], repair: { request: sha(), available: true } }),
  ];
});

export const toReview = () => [branch("pay/errors", "Explain declined cards in the language of the customer", named.lee, { time: minutes(130), pull: pull(27, "Explain declined cards in the language of the customer", "changed", named.jo) }),
  branch("docs/api", "Describe the stock API", named.kim, { time: minutes(20), pull: pull(35, "Describe the stock API", "review") })];

export const first = { by: named.jo, why: "customers can’t pay", time: minutes(2) };

// risky is work that the project's risk hook holds, though somebody approved its pull request.
export const risky = more => request("pay/refunds", "Retry failed refunds until the bank has answered", named.priya, "held", { pull: pull(37, "Retry failed refunds until the bank has answered", "approved", named.sam), reason: "needs-approval",
  risk: { level: "high", reason: "changes how money is paid back", approval: "needs somebody from the payments team", alone: true }, why: "the risk hook holds it: needs somebody from the payments team", since: minutes(18), lines: 160, ...more });

// busy is an ordinary moment with work in every stretch of the river.
export const busy = change => snapshot((d, o) => {
  const { soak, production, queue: q, at } = o;
  back(soak, 3, at(3));
  checking(soak, at(0), running("soak", 74));
  Object.assign(production.environment, { ready: "", newer: 0 });
  q.branches = [...drafts(), branch("search/recent", "Remember recent searches on this device", named.ann, { on: "search/filters" }),
    branch("fix/login", "Let people log in again after their session has expired", named.kim, { hotfix: "production", commits: 1, lines: 20 })];
  q.requests = [request("cart/total", "Round totals in the cart the way the receipt does", named.sam, "checking"), request("fix/double", "Don’t charge twice when the bank answers after the timeout", named.kim, "waiting", { first, passed: checks, lines: 14 }),
    ...stack(), request("mail/queue", "Send mail from a queue, so that a slow provider can’t hold up an order", named.kim, "waiting", { lines: 900, passed: ["format"] }), failed(), conflict(), risky()];
  q.worker.checks = [...but("test", "page"), running("test", 40), running("page", 31)];
  q.worker.pool = pool();
  // Most of it is by agents, and some of them did several things.
  [...q.requests, ...q.branches].forEach((w, i) => { if (i % 5 !== 3) w.agents = [session(w.author, i % 3)]; });
  [...q.requests, ...q.branches].forEach((w, i) => { w.folders = [["checkout"], ["services/search/src/main/java/com/acme"], ["checkout", "mail"], ["stock"]][i % 4]; });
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
