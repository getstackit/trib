// Hotfixes, on their way and live.
import { ago, running, snapshot } from "../project.js";
import { busy, failed, first, request } from "../work.js";

const fix = (d, stage, fixes, more) => {
  const e = stage.environment, commits = ["a", "b"].map(c => c.repeat(40)), live = fixes.findIndex(f => f.live);
  Object.assign(e, { ready: "", newer: 0, running: live < 0 ? e.running : commits[live] });
  e.hotfix = { branch: `trib/hotfix/${stage.name}`, tip: fixes.length ? commits[0] : e.running, base: d.commits[stage.behind].sha, requests: [], ...more,
    fixes: fixes.map((f, i) => ({ sha: commits[i], title: ["Stop login from looping", "Refuse an empty password"][i], author: "kim", ...f })) };
};

export default {
  hotfix: () => snapshot((d, { production }) => fix(d, production, [{ live: true }], { merge: { state: "checking" } })),
  hotfixReady: () => snapshot((d, { production, at }) => {
    fix(d, production, [{ live: false, skipped: ["soak"], checks: [running("soak", 30)] }], { merge: { state: "checking" } });
    Object.assign(production.environment, { ready: at(0), newer: 5 });
  }),
  hotfixChecked: () => snapshot((d, { production, at }) => {
    fix(d, production, [], { requests: [{ sha: "c".repeat(40), branch: "fix/login", title: "Let people log in again", state: "checking", since: ago(50) }] });
    Object.assign(production.environment, { ready: at(0), newer: 5 });
  }),
  urgent: () => busy((d, { queue }) => {
    queue.requests = [failed({ state: "held", why: "test failed once merged with main; making sure that it isn’t because of the environment" }),
      request("trib/hotfix/production", "Stop login from looping", "kim", "waiting", { first }), request("mail/queue", "Send mail from a queue", "kim", "waiting")];
  }),
  hotfixStuck: () => snapshot((d, { production }) => fix(d, production, [{ live: true }], { merge: { state: "returned", why: "conflicts with main in login/session.go" } })),
  hotfixLanded: () => snapshot((d, { production, at }) => { fix(d, production, [{ live: true, in: at(2), how: "merged" }]); d.commits[2].hotfixes = ["a".repeat(40)]; }),
  lacks: () => snapshot((d, { production, at }) => {
    fix(d, production, [{ live: true }], { merge: { state: "checking" } });
    Object.assign(production.environment, { ready: at(0), newer: 5, refused: "it lacks a hotfix", missingHotfix: production.environment.hotfix.fixes[0].sha });
  }),
};
