// What events.json has.
// The activity of single things comes first, and what a whole project says is in logged.js.
import { minutes, named, opened, shaOf, short, workerName } from "./project.js";

// What happened, newest first.
let count = 0;

const event = (kind, minute, text, more) => ({ n: ++count, time: minutes(minute), kind, text, ...more });
const newest = events => events.toSorted((a, b) => b.n - a.n);
const landed = shaOf(0);

export const events = {
  ongoing: newest([
    event("stage-checking", 1.3, `soak: checking ${short(0)}`, { stage: "soak", commit: landed, of: ["stage soak " + landed] }),
    event("check-started", 1.2, "soak: soak started", { stage: "soak", check: "soak", commit: landed, of: ["stage soak " + landed] }),
    event("promotion-changed", .7, `production: promotion to ${short(0)} by ${named.ann}: deploying: page is queued`, { stage: "production", commit: landed, id: "ship", state: "deploying", of: ["promotion ship"] })]),
  activity: newest([
    event("work-handed-over", 16, "handed over: Round totals", { branch: "cart/total", landing: "a", title: "Round totals" }),
    event("work-checking", 14, "trying to land: Round totals", { branch: "cart/total", landing: "a", run: "one" }),
    event("check-failed", 12, "test failed", { check: "test", run: "one", tests: ["TestTax"] }),
    event("run-ended", 12, "split to find out why", { run: "one", state: "split" }),
    event("check-passed", 10, "test passed", { check: "test", run: "two", seconds: 81 }),
    event("work-landed", 9, "landed: Round totals", { branch: "cart/total", title: "Round totals", by: named.sam, landing: "a", run: "two", seconds: 420, commit: landed }),
    event("branches-deleted", 5, "deleted 2 landed branches", { branches: ["cart/total", "help/page"], commits: [landed, landed] }),
    event("promotion-changed", 1, "production: promotion refused", { stage: "production", state: "refused", url: "https://example.org/deploy" })].map(e => e.run ? { ...e, of: ["run " + e.run] } : e)),
  outcomes: newest([
    event("run-ended", 12, "didn’t land, waiting to retry", { state: "postponed" }),
    event("run-ended", 9, "didn’t land, interrupted", { state: "interrupted" }),
    event("hotfix-landed", 2, "production: hotfix can go there", { branch: "fix/login", title: "Restore login", run: "h", of: ["run h"], stage: "production" })]),
  single: newest([
    event("work-dropped", 70, "dropped: Try a darker theme (old/theme)", { title: "Try a darker theme", by: named.sam, branch: "old/theme" }),
    event("work-returned", 34, "handed back: Read stock from the warehouse API instead of the nightly import (stock/api): test failed", { title: "Read stock from the warehouse API instead of the nightly import", by: named.lee, branch: "stock/api" }),
    event("work-started", 21, "started: Pay with a phone, in the app and in the browser (pay/wallet)", { title: "Pay with a phone, in the app and in the browser", by: named.kim, branch: "pay/wallet" }),
    event("environment-changed", 12, `staging: runs ${short(0)} now`, { commit: landed, stage: "staging" }),
    event("stage-failed", 4, `soak: ${short(0)} failed soak`, { commit: landed, stage: "soak" })]),
  steps: newest([
    event("stage-checking", 9, `soak: checking ${short(0)}`, { stage: "soak", commit: landed }),
    event("check-started", 9, "soak: soak started", { stage: "soak", check: "soak", commit: landed }),
    event("check-failed", 7, "soak: soak failed in 1m52s", { stage: "soak", check: "soak", commit: landed }),
    event("check-started", 7, "soak: soak started", { stage: "soak", check: "soak", commit: landed }),
    event("check-passed", 4, "soak: soak passed in 2m58s", { stage: "soak", check: "soak", commit: landed }),
    event("stage-passed", 4, `soak: ${short(0)} passed`, { stage: "soak", commit: landed })].map(e => ({ ...e, of: [`stage soak ${landed}`] }))),
  runs: newest([
    ...[["6", "stock/count", "Count items in the basket, not lines", named.lee], ["6", "help/page", "Link the help page from each step of the checkout", named.kim]].map(([run, branch, title, by]) => event("work-checking", 27, `checking: ${title}`, { run, branch, title, by, base: shaOf(1), among: 2 })),
    event("check-started", 27, "test started", { run: "6", branch: "stock/count", check: "test" }), event("check-passed", 26.8, "vet passed in 12s", { run: "6", branch: "stock/count", check: "vet", seconds: 12 }), event("check-passed", 25.4, "test passed in 1m36s", { run: "6", branch: "stock/count", check: "test", seconds: 96 }),
    event("run-ended", 25.4, "ready to land: 2 together", { run: "6", branch: "stock/count", state: "passed" }), event("run-started", 25.3, "run started: Count items in the basket, not lines and 1 more, which passed before", { run: "7", title: "Count items in the basket, not lines", among: 2, checked: ["6"] }),
    ...[["stock/count", "Count items in the basket, not lines", named.lee, 168], ["help/page", "Link the help page from each step of the checkout", named.kim, 131]].map(([branch, title, by, seconds]) => event("work-landed", 25.2, `landed: ${title}`, { run: "7", branch, title, by, seconds, commit: landed })),
    ...[["cart/total", "Round totals in the cart the way the receipt does", named.sam], ["stock/api", "Read stock from the warehouse API instead of the nightly import", named.lee]].map(([branch, title, by]) => event("work-checking", 16, `checking: ${title}`, { run: "1", branch, title, by, base: shaOf(1), among: 2 })),
    event("check-started", 16, "test started", { run: "1", branch: "cart/total", check: "test" }), event("check-passed", 15.6, "vet passed in 12s", { run: "1", branch: "cart/total", check: "vet", seconds: 12 }),
    event("check-failed", 14, "test failed in 1m40s", { run: "1", branch: "cart/total", check: "test", seconds: 100 }), event("run-ended", 14, "2 together failed test", { run: "1", branch: "cart/total", state: "split", checks: ["test"], why: "test failed" }),
    event("work-checking", 13, "checking: Round totals in the cart the way the receipt does", { run: "2", from: "1", branch: "cart/total", title: "Round totals in the cart the way the receipt does", by: named.sam, base: shaOf(1) }),
    event("check-started", 13, "test started", { run: "2", branch: "cart/total", check: "test" }), event("check-passed", 11, "test passed in 1m38s", { run: "2", branch: "cart/total", check: "test", seconds: 98 }),
    event("work-landed", 11, "landed: Round totals in the cart the way the receipt does", { run: "2", branch: "cart/total", title: "Round totals in the cart the way the receipt does", by: named.sam, commit: landed }),
    event("work-checking", 9.8, "checking: Add a search box to the header of every page", { run: "4", branch: "search/box", title: "Add a search box to the header of every page", by: named.ann, base: landed }),
    event("check-started", 9.7, "landing Add a search box to the header of every page (search/box): test started", { run: "4", branch: "search/box", check: "test" }), event("check-passed", 9.4, "landing Add a search box to the header of every page (search/box): vet passed in 12s", { run: "4", branch: "search/box", check: "vet", seconds: 12 }),
    event("check-interrupted", 4.2, `landing Add a search box to the header of every page (search/box): test was interrupted after 5m33s on ${workerName(0)}: its worker went quiet`, { run: "4", branch: "search/box", check: "test", seconds: 333, worker: workerName(0), why: "its worker went quiet" }),
    event("check-started", 4.2, "landing Add a search box to the header of every page (search/box): test started", { run: "4", branch: "search/box", check: "test" }), event("check-passed", 3, "landing Add a search box to the header of every page (search/box): test passed in 1m6s", { run: "4", branch: "search/box", check: "test", seconds: 66 }),
    event("work-landed", 3, `landed: Add a search box to the header of every page (search/box) as ${short(0)}`, { run: "4", branch: "search/box", title: "Add a search box to the header of every page", by: named.ann, commit: landed, pulls: [opened(32, named.ann, named.jo)] }),
    event("work-checking", 1, "checking: Send mail from a queue, so that a slow provider can’t hold up an order", { run: "3", branch: "mail/queue", title: "Send mail from a queue, so that a slow provider can’t hold up an order", by: named.kim, base: landed }),
    event("check-started", 1, "test started", { run: "3", branch: "mail/queue", check: "test" }),
    ...[["work-checking", 1.6, "trying to land: Round totals in the cart the way the receipt does (cart/total), 4 together", { branch: "cart/total", title: "Round totals in the cart the way the receipt does", by: named.sam, base: landed, among: 4 }], ["check-started", 1.5, "landing Round totals in the cart the way the receipt does (cart/total) and 3 more: test started"],
      ["check-interrupted", .7, `landing Round totals in the cart the way the receipt does (cart/total) and 3 more: test was interrupted after 48s on ${workerName(0)}: its worker went quiet`, { seconds: 48, worker: workerName(0), why: "its worker went quiet" }], ["check-started", .7, "landing Round totals in the cart the way the receipt does (cart/total) and 3 more: test started"]].map(([kind, at, says, more]) => event(kind, at, says, { run: "5", branch: "cart/total", ...kind === "work-checking" ? {} : { check: "test" }, ...more })),
    ].map(e => ({ ...e, of: [`run ${e.run}`] }))),
};
