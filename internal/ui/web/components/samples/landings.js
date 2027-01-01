// What landed before, as in history.json.
import { checks, history, minutes, random, shaOf, skewed, titles, usual } from "./project.js";

export function recentLandings() {
  const past = landedBefore();
  // Keep an empty hour between groups no matter when the chart is viewed.
  const ago = [185, 165, 25, 5];
  return { ...past, landings: past.landings.slice(-4).map((l, i) => ({ ...l, time: minutes(ago[i]) })) };
}

// How often a change needs each check. The others are for files that few changes touch.
const needed = { format: 1, lint: .9, vet: .8, types: .6, licenses: .1, "api-docs": .15, migrations: .15, test: .8, "test-orders": .5, "test-search": .35, "test-mail": .3, page: .4 };
const memory = { lint: 1.4e9, vet: 1.1e9, types: 7e8, test: 640e6, "test-orders": 520e6, "test-search": 910e6, "test-mail": 310e6, page: 1.2e9 };

// landedBefore is what history.json has: how the commits of the branch landed. Tests got slower lately.
export function landedBefore() {
  const next = random(11);
  const landings = history().map(({ sha, title, author, ago, run, waited }, i) => {
    const passed = waited < 12, own = Object.fromEntries(checks.filter(name => !passed && next() < needed[name]).map(name => [name, skewed(next, usual[name] * (name === "test" && i < 24 ? 1.9 : 1), .25)]));
    const longest = Math.max(0, ...Object.values(own)), parts = longest * .9, again = !passed && next() < .12 ? waited * .3 : 0;
    const spent = passed ? 0 : Math.min(parts, waited - again), evidence = next(), review = next();
    return { commit: sha, title, author, time: minutes(ago), run, seconds: waited, evidence: evidence < .08 ? undefined : evidence < .2 ? "none" : "some", review: review < .3 ? "reviewed" : review < .4 ? "own" : "none",
      phases: { approval: 0, queue: waited - spent - again, again, checks: spent },
      ...Object.keys(own).length ? { ran: own, memory: Object.fromEntries(Object.keys(own).filter(name => memory[name]).map(name => [name, skewed(next, memory[name], .1)])) } : {} };
  });
  // Soak got faster, and production hasn’t been checked lately.
  const passed = (n, seconds) => Array.from({ length: n }, (_, i) => ({ commit: shaOf(n - i), time: minutes((n - i) * 24), seconds: seconds(i), memory: skewed(next, 24e7, .05) }));
  const later = [{ stage: "soak", name: "soak", runs: passed(40, i => i === 17 ? 380 : skewed(next, i < 30 ? 134 : 81, .08)) }, { stage: "staging", name: "opens", runs: passed(28, () => skewed(next, 1.9)) }, { stage: "production", name: "opens", runs: [] }];
  const last = { fast: Object.fromEntries(checks.map((name, i) => [name, { time: minutes(9 + i * i * 7), ...name === "test" ? { time: minutes(14), failed: true } : {} }])), soak: { soak: { time: minutes(24) } }, staging: { opens: { time: minutes(24) } }, production: {} };
  return { landings: landings.reverse(), checks, later, last, failed: [
    { run: "r3", time: minutes(34), title: titles[1], among: 3, checks: ["test"] }, { run: "r2", time: minutes(70), title: titles[3], among: 1, checks: ["vet", "test"] }] };
}
