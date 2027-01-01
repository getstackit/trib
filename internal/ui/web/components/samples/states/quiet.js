// Little or nothing is on its way.
import { all, back, but, checking, checks, dials, minutes, named, running, snapshot } from "../project.js";
import { branch, pull, request } from "../work.js";
import { pooled } from "../workers.js";

export default {
  healthy: () => snapshot(),
  // Most checks passed on the work itself, so only one had to run again.
  proven: () => snapshot((d, { fast, soak, production, at }) => {
    fast.checks = [{ name: "test", state: "passed", seconds: 104 }, ...all(["format", "static-analysis", "test-orders", "test-search", "test-mail"], "passed", { evidence: at(1) }), ...all(["links", "page"], "passed", { evidence: at(4) }), ...all(["licenses"], "passed", { reused: true })];
    for (const s of [fast, soak]) s.clean = { commit: at(0), time: minutes(70), passed: at(0) };
    Object.assign(production, { state: "waiting", checks: [], waiting: "it hasn’t taken any orders since it started", behind: 5, tagged: at(5), environment: { ...production.environment, running: at(0), behind: 0, ready: "", newer: 0 } });
  }),
  emptyWithWorkers: () => pooled(),
  closedOnly: () => snapshot((d, { queue }) => {
    queue.branches = [branch("cart/total", "Round totals in the cart the way the receipt does", named.sam, { pull: { ...pull(42, "Round totals in the cart the way the receipt does", "closed"), ended: minutes(5) } })];
  }),
  current: () => snapshot((d, { fast, production, at }) => {
    Object.assign(production, { state: "waiting", checks: [], waiting: "the new version hasn’t passed staging yet", target: at(0) });
    Object.assign(production.environment, { running: at(0), behind: 0, ready: "", newer: 0 });
    Object.assign(production.environment.promotions[0], { commit: at(0), time: minutes(5), accepted: minutes(4), ended: minutes(2) });
    fast.flaky = ["test", "test-search", "page", "vet", "lint"].flatMap((check, i) =>
      Array.from({ length: 8 - i }, (_, j) => ({ check, by: "land", branch: "cart/total", commit: at(j), time: minutes(70 + j * 200), failed: 1 })));
  }),
  one: () => snapshot((d, { queue }) => { queue.requests = [request("cart/total", "Round totals in the cart the way the receipt does", named.sam, "waiting")]; }),
  idle: () => snapshot(d => { d.dials = dials({ landing: { value: 0 }, wait: { value: undefined }, checks: { value: undefined }, first: { value: undefined, of: undefined, limit: undefined } }); }),
  young: () => snapshot(d => { d.dials = [{ name: "landing", value: 40, limit: 900 }, { name: "wait", value: 95 }, { name: "checks", value: 61 }, { name: "first" }]; }),
  unverified: () => snapshot((d, { fast }) => Object.assign(fast, { state: "waiting", tagged: "", target: "", checks: all(checks, "waiting") })),
  waiting: () => snapshot((d, { fast, soak, at, queue }) => {
    back(fast, 2, at(2));
    checking(fast, at(0), ...but("test"), running("test", 40));
    back(soak, 4, at(4));
    Object.assign(soak, { state: "checking", target: at(2), checks: all(["soak"], "waiting") });
    queue.requests = [request("cart/total", "Round totals in the cart the way the receipt does", named.sam, "checking"), request("mail/queue", "Send mail from a queue, so that a slow provider can’t hold up an order", named.kim, "waiting")];
  }),
  times: () => snapshot((d, { fast, at, queue }) => {
    fast.outages = [{ commit: at(2), culprit: at(3), checks: ["test"], began: minutes(400), ended: minutes(380), fixed: at(1), why: "the cache kept old prices" }];
    fast.flaky = [{ check: "test", by: "land", branch: "cart/total", commit: at(1), time: minutes(70) }, { check: "test", by: "commit", commit: at(4), time: minutes(300) }];
    queue.landed = [0, 1, 2].map(i => ({ commit: at(i), title: d.commits[i].title, waited: d.commits[i].waited, together: i === 1 ? 3 : 1, time: d.commits[i].time }));
  }),
};
