// What events.json has of the commits on the branch: how each came there, and how soak and staging went.
import { checks, history, minutes, random, shaOf, skewed, usual, workerName } from "./project.js";

// logged goes back this many commits, from the second newest on, since events.js has what happens now.
export function logged(count = 24) {
  const next = random(5), all = [], commits = history().slice(1, count);
  const put = (ago, kind, text, more) => all.push({ time: minutes(ago), ago, kind, text, ...more });
  for (const run of new Set(commits.map(c => c.run))) {
    const group = commits.filter(c => c.run === run), [tip] = group, base = shaOf(commits.indexOf(group.at(-1)) + 2), landed = tip.ago, of = [`run ${run}`];
    const among = group.length, took = Math.min(...group.map(c => c.waited)) / 60 * .8, began = landed + took, names = `${tip.title} (${tip.branch})${among > 1 ? ` and ${among - 1} more` : ""}`;
    for (const c of group) {
      const about = { branch: c.branch, title: c.title, by: c.author, landing: c.sha, ...c.agents ? { agent: c.agents[0] } : {} };
      if (next() < .5) put(landed + c.waited / 60 + 5 + 60 * next(), "work-started", `started: ${c.title} (${c.branch})`, about);
      put(landed + c.waited / 60, "work-handed-over", `handed over: ${c.title} (${c.branch})`, about);
      put(began, "work-checking", `checking: ${c.title} (${c.branch})`, { ...about, run, base, among, of });
      put(landed, "work-landed", `landed: ${c.title} (${c.branch}) as ${c.sha.slice(0, 8)}`, { ...about, run, base, among, commit: c.sha, seconds: c.waited, of });
    }
    // Work that landed at once had passed before.
    for (const check of checks) {
      const seconds = Math.min(skewed(next, usual[check]), took * 60), about = { run, branch: tip.branch, check, of };
      if (took < .2 || next() < .4) { put(began, "check-skipped", `landing ${names}: ${check} passed before`, { ...about, evidence: base }); continue; }
      const worker = workerName(Math.floor(next() * 4));
      put(began - .01, "check-started", `landing ${names}: ${check} started`, { ...about, worker });
      put(began - .01 - seconds / 60, "check-passed", `landing ${names}: ${check} passed in ${Math.round(seconds)}s`, { ...about, worker, seconds });
    }
    put(landed + .01, "run-ended", `ready to land: ${names}`, { run, branch: tip.branch, state: "passed", of });
    const soak = { stage: "soak", commit: tip.sha, of: [`stage soak ${tip.sha}`] }, seconds = skewed(next, 134, .1), done = landed - .1 - seconds / 60;
    put(landed - .1, "stage-checking", `soak: checking ${tip.sha.slice(0, 8)}`, soak);
    put(landed - .1, "check-started", "soak: soak started", { ...soak, check: "soak" });
    put(done, "check-passed", `soak: soak passed in ${Math.round(seconds)}s`, { ...soak, check: "soak", seconds });
    put(done, "stage-passed", `soak: ${tip.sha.slice(0, 8)} passed`, soak);
    put(done - 1.5, "environment-changed", `staging: runs ${tip.sha.slice(0, 8)} now`, { stage: "staging", commit: tip.sha });
  }
  return all.toSorted((a, b) => b.ago - a.ago).map(({ ago, ...e }, i) => ({ n: -i, ...e }));
}
