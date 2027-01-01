// A check failed on the branch.
import { back, checking, failing, minutes, running, snapshot } from "../project.js";
import { busy } from "../work.js";

const broken = {
  broken: () => snapshot((d, { fast, soak, staging, production, at }) => {
    for (const stage of [fast, soak, staging]) back(stage, 3, at(3));
    Object.assign(staging.environment, { running: at(3), behind: 3 });
    Object.assign(production.environment, { ready: at(3), newer: 2 });
    failing(fast, at(0), "test");
    fast.outages = [{ commit: at(0), checks: ["test"], began: minutes(5) }];
    fast.searches = [{ check: "test", among: 3 }];
  }),
  found: () => snapshot((d, { fast, at }) => {
    back(fast, 3, at(3));
    failing(fast, at(0), "test");
    fast.outages = [{ commit: at(0), checks: ["test"], began: minutes(9), output: "--- FAIL: TestPrices (0.12s)\n    prices_test.go:18: got 900, want 1000" }];
    fast.searches = [{ check: "test", among: 3, culprit: at(1), fix_state: "manual", answer: `${at(1).slice(0, 8)} broke it` }];
  }),
  repaired: () => snapshot((d, { fast, at }) => {
    fast.outages = [{ commit: at(2), culprit: at(3), checks: ["test"], began: minutes(40), ended: minutes(20), fixed: at(1), why: "the cache kept old prices" }];
  }),
  quarantine: () => snapshot((d, { fast, at, queue }) => {
    d.commits[0].quarantined = [at(1), at(2), at(3)];
    fast.outages = [{ commit: at(1), checks: ["test"], began: minutes(14), ended: minutes(9), quarantine: at(0), among: 3 }];
    queue.quarantine = { commit: at(0), suspects: [at(1), at(2), at(3)], out: [] };
  }),
  stageFailed: () => snapshot((d, { soak, at }) => {
    back(soak, 4, at(4));
    failing(soak, at(0), "soak");
    soak.outages = [{ commit: at(0), checks: ["soak"], began: minutes(5) }];
    soak.searches = [{ check: "soak", among: 4 }];
  }),
  // Soak passed, and failed when it ran again in a fresh checkout. The last commit to pass that fails now too.
  recheckFailed: () => snapshot((d, { soak, at }) => {
    soak.clean = { commit: at(0), time: minutes(27), failed: ["soak"], passed: at(4), changed: ["soak"], broke: [`soak: now fails on ${at(4).slice(0, 8)} too, which passed before, so no commit since then broke it`],
      output: "--- FAIL: TestCartsSettle (71.2s)\n    settle_test.go:310: seed 202612301100: 2 carts never settled" };
  }),
  recheckFound: () => snapshot((d, { fast, at }) => {
    fast.clean = { commit: at(0), time: minutes(27), failed: ["test"], passed: at(4), culprits: { test: at(2) }, broke: [`test: broken by ${at(2).slice(0, 8)}`],
      output: "--- FAIL: TestCart (0.31s)\n    cart_test.go:42: got 3, want 4" };
  }),
  // Trib looks for what broke soak while it checks a newer commit there.
  triaging: () => snapshot((d, { soak, staging, production, at }) => {
    for (const stage of [soak, staging, production]) back(stage, 6, at(6));
    for (const { environment: e } of [staging, production]) Object.assign(e, { running: at(6), behind: 6, ready: "", newer: 0 });
    checking(soak, at(0), running("soak", 85));
    soak.outages = [{ commit: at(1), checks: ["soak"], began: minutes(9) }];
    soak.searches = [{ check: "soak", among: 5, left: [at(1), at(2), at(3)], trying: at(2) }];
  }),
  // An older trib watch only says how many commits it can be.
  triagingAll: () => { const d = broken.triaging(); for (const s of d.stages) for (const q of s.searches) delete q.left, delete q.trying; return d; },
  flaky: () => busy(d => {
    d.stages[0].clean = { commit: d.stages[0].tagged, time: minutes(12), random: ["test (TestCartKeepsItsPrices) fails at random: it failed 2 of 3 times in a fresh checkout"] };
    d.stages[0].flaky = [70, 300, 2000].map((n, i) => ({ check: "test", by: i ? "commit" : "land", branch: i ? "" : "cart/total", commit: d.commits[i].sha, time: minutes(n), failed: 1, output: i ? "" : "--- FAIL: TestCartKeepsItsPrices (5.01s)\n    cart_test.go:88: timed out waiting until the cart is saved" }));
  }),
};

export default broken;
