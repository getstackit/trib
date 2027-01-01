// Versions on their way to an environment.
import { ago, all, back, checking, minutes, named, running, snapshot } from "../project.js";
import { busy } from "../work.js";

const environments = {
  environments: () => snapshot((d, { fast, soak, staging, production, at }) => {
    const dev = { ...staging, name: "dev", environment: { ...staging.environment, promotions: [] } };
    const qa = { ...staging, name: "qa", checks: all(["integration"]), environment: { running: at(1), behind: 1, after: "dev", deploys: true, ready: at(0), newer: 1 } };
    checking(back(qa, 2, at(2)), at(1), running("integration", 36));
    const uat = { ...staging, name: "uat", checks: all(["checkout"]), target: at(2), environment: { running: at(2), behind: 2, after: "qa", deploys: true } };
    const performance = { ...soak, name: "performance", checks: all(["backtest", "compare"]), target: at(2), timings: [] };
    Object.assign(production.environment, { after: "performance", ready: at(2), newer: 3 });
    d.stages = [fast, soak, dev, qa, back(uat, 2, at(2)), back(performance, 2, at(2)), production];
  }),
  // The shop and its command are released apart, both after soak.
  apps: () => snapshot((d, { fast, soak, production, at }) => {
    const shop = { ...production, name: "shop", after: "soak", environment: { ...production.environment, after: "soak", ready: at(0), newer: 5 } };
    const command = { ...production, name: "command", after: "soak", tagged: at(2), behind: 2, target: at(2),
      environment: { ...production.environment, after: "soak", running: at(2), behind: 2, ready: at(0), newer: 2, promotions: [] } };
    d.stages = [fast, soak, shop, command];
  }),
  releaseProof: (passed = false, needs) => snapshot((d, { production, at }) => {
    const name = "proven-landing", state = passed ? "passed" : "pending", build = at(0).slice(0, 8);
    needs ??= [
      { name: "A landed change", state: passed ? "passed" : "waiting", reason: passed ? `Production landed a change while it ran ${build}.` : `Production has to land a change while it runs ${build}. Any change will do, but somebody has to land one.` },
      { name: "A full check", ...passed ? { state: "passed", reason: `Production ran it in fast on ${build}.` }
        : { state: "running", started: ago(1100), reason: "Production is running every check again, without earlier results: 5 of 14 done, now test-3. You needn’t do anything, but work that lands can make it start over, for up to an hour." } }];
    const reason = passed ? "done" : `waiting for a change to land on ${build}`;
    Object.assign(production.environment, { ready: at(0), requires: [name], hooks: [{ name, state, reason, needs }], refused: passed ? "" : `${name} ${state} — ${reason}` });
  }),
  // People have to agree before a version goes to production, and a hook says how risky it is.
  signOff: (state = "pending") => snapshot((d, { production }) => {
    const hooks = [{ name: "sign-off", state, reason: { pending: `${named.ann} or ${named.jo} has to approve it in the release sheet.`, failed: `${named.jo}: refunds are paid twice in the test shop.`, passed: `${named.jo} approved it` }[state] },
      { name: "risk", advisory: true, state: "failed", reason: "2 of 5 changes touch payments" }];
    Object.assign(production.environment, { requires: ["sign-off"], hooks, refused: state === "passed" ? "" : `sign-off ${state} — ${hooks[0].reason}` });
  }),
  signedOff: () => environments.signOff("passed"),
  refusedByHook: () => environments.signOff("failed"),
  drift: () => snapshot((d, { production, staging, at }) => {
    Object.assign(staging, { state: "stuck", checks: [], error: "The version endpoint didn’t answer." });
    Object.assign(staging.environment, { running: at(3), behind: 3, ready: at(0), newer: 3, promotions: [] });
    production.environment.strays = [{ service: "checkout", commit: at(1), wants: at(5), since: minutes(2) }];
    production.environment.held = [{ service: "shop", commit: at(0), url: "https://example.com/deployments/1" }];
  }),
  versioned: () => snapshot((d, { production }) => { production.environment.asks = ["version", "release_train"]; }),
  nothingReady: () => snapshot((d, { soak, production, at }) => { back(soak, 5, at(5)); checking(soak, at(0), running("soak", 74)); Object.assign(production.environment, { ready: "", newer: 0 }); }),
  deploying: () => snapshot((d, { production, at }) => { production.environment.promotions.unshift({ commit: at(0), from: at(5), by: `${named.ann} on the page`, time: ago(42), accepted: ago(40), started: true, state: "deploying" }); }),
  publishing: () => snapshot((d, { production, at }) => {
    const job = (name, state, more) => ({ name, state, worker: "cloud", url: "https://example.com/log", ...more });
    production.environment.ready = at(0);
    production.environment.promotions.unshift({ commit: at(0), from: at(5), by: named.ann, time: ago(82), accepted: ago(80), started: true, state: "deploying",
      why: "v1.4.0 · running Images / Publish · running Programs / Build archives · queued Install on Mac · 1 passed", url: "https://example.com/run",
      jobs: [job("Check tag", "passed", { started: ago(78), ended: ago(65) }), job("Images", "running", { step: "Publish", started: ago(61) }),
        job("Programs", "running", { step: "Build archives", started: ago(55) }), job("Install on Mac", "queued")] });
  }),
  together: () => snapshot((d, { soak, production, at }) => {
    checking(back(soak, 1, at(1)), at(0), running("soak", 74));
    production.environment.promotions.unshift({ id: "ship", why: "watcher is building", commit: at(0), from: at(5), by: `${named.ann} on the page`, time: ago(42), accepted: ago(40), started: true, state: "deploying" });
  }),
  deployRefused: () => snapshot((d, { production, at }) => {
    production.environment.promotions.unshift(
      { id: "late", commit: at(1), time: ago(16), ended: ago(15), state: "refused", why: "the request was too old" },
      { id: "ship", commit: at(0), from: at(5), by: named.ann, time: ago(42), accepted: ago(40), started: true, state: "deploying",
        jobs: [{ name: "Images", state: "running", step: "Publish", started: ago(20) }] });
  }),
  goingBack: () => snapshot((d, { production, at }) => { production.environment.promotions.unshift({ commit: at(8), from: at(5), by: `${named.ann} on the page`, time: ago(42), accepted: ago(40), started: true, state: "deploying" }); }),
  manyStages: () => busy((d, { fast, soak, staging, production, at }) => {
    const together = (name, checks, after) => ({ ...staging, name, checks: all(checks), environment: { ...staging.environment, after } });
    d.stages = [fast, soak, { ...soak, name: "performance", checks: all(["compare"]) }, staging, together("qa", ["integration"], "staging"), together("demo", ["opens"], "qa"), together("canary", ["errors"], "demo"), production];
    production.environment.after = "canary";
    production.environment.promotions.unshift({ commit: at(0), from: at(5), by: `${named.ann} on the page`, time: ago(42), accepted: ago(40), started: true, state: "deploying" });
  }),
  manyApps: () => busy((d, { fast, soak, staging }) => {
    d.stages = [fast, soak, ...["shop", "admin", "search", "command", "mail"].map(name => ({ ...staging, name, after: "soak" }))];
  }),
  deployFailed: () => snapshot((d, { production, at }) => { production.environment.promotions.unshift({ commit: at(0), from: at(5), by: `${named.ann} on the page`, time: minutes(8), accepted: minutes(8), started: true, ended: minutes(6), state: "failed", why: "the new version never answered" }); }),
};

export default environments;
