// Hotfixes, on their way and live.
import { ago, named, running, shaOf, short, snapshot } from "../project.js";
import { busy, failed, first, request } from "../work.js";

const fix = (d, stage, fixes, more) => {
  const e = stage.environment, commits = [shaOf(811), shaOf(812)], live = fixes.findIndex(f => f.live);
  Object.assign(e, { ready: "", newer: 0, running: live < 0 ? e.running : commits[live] });
  e.hotfix = { branch: `trib/hotfix/${stage.name}`, tip: fixes.length ? commits[0] : e.running, base: d.commits[stage.behind].sha, requests: [], ...more,
    fixes: fixes.map((f, i) => ({ sha: commits[i], title: ["Stop login from looping when cookies are blocked", "Refuse an empty password"][i], author: named.kim, ...f })) };
};

export default {
  hotfix: () => snapshot((d, { production }) => fix(d, production, [{ live: true }], { merge: { state: "checking" } })),
  hotfixReady: () => snapshot((d, { production, at }) => {
    fix(d, production, [{ live: false, skipped: ["soak"], checks: [running("soak", 30)] }], { merge: { state: "checking" } });
    Object.assign(production.environment, { ready: at(0), newer: 5 });
  }),
  hotfixChecked: () => snapshot((d, { production, at }) => {
    fix(d, production, [], { requests: [{ sha: shaOf(813), branch: "fix/login", title: "Let people log in again after their session has expired", state: "checking", since: ago(50) }] });
    Object.assign(production.environment, { ready: at(0), newer: 5 });
  }),
  urgent: () => busy((d, { queue }) => {
    queue.requests = [failed({ state: "held", why: "test failed once merged with main; making sure that it isn’t because of the environment" }),
      request("trib/hotfix/production", "Stop login from looping when cookies are blocked", named.kim, "waiting", { first }), request("mail/queue", "Send mail from a queue, so that a slow provider can’t hold up an order", named.kim, "waiting")];
  }),
  hotfixStuck: () => snapshot((d, { production }) => fix(d, production, [{ live: true }], { merge: { state: "returned", why: "conflicts with main in login/session.go" } })),
  hotfixLanded: () => snapshot((d, { production, at }) => { fix(d, production, [{ live: true, in: at(2), how: "merged" }]); d.commits[2].hotfixes = [shaOf(811)]; }),
  lacks: () => snapshot((d, { production, at }) => {
    fix(d, production, [{ live: true }], { merge: { state: "checking" } });
    Object.assign(production.environment, { ready: at(0), newer: 5, refused: "it lacks a hotfix", missingHotfix: production.environment.hotfix.fixes[0].sha });
  }),
};
