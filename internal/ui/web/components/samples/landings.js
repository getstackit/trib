// What landed before, as in history.json.
import { checks, minutes, titles } from "./project.js";

export function recentLandings() {
  const past = landedBefore();
  return { ...past, landings: past.landings.slice(-4) };
}

// landedBefore is what history.json has: two days of landings, busier in the evening, with a slow spell.
export function landedBefore() {
  const landings = [], ran = { format: 1.2, vet: 12, test: 104 };
  for (let i = 0; i < 70; i++) {
    const ago = 2 + (i % 35) * 9 + (i > 34 ? 1500 : 0), slow = i % 35 > 24 ? 700 : 0, wave = (i * 7) % 11, checks = 70 + wave * 9, again = i % 9 === 4 ? 140 : 0, line = 40 + wave * 14 + slow * (wave / 6);
    landings.push({ commit: String(i).padStart(40, "0"), title: titles[i % titles.length], author: ["ann", "sam", "kim"][i % 3], time: minutes(ago), evidence: i % 10 === 9 ? undefined : i % (i > 34 ? 3 : 9) === 1 ? "none" : "some", review: i > 62 ? undefined : i % 4 === 1 ? "reviewed" : i % 9 === 2 ? "own" : "none", seconds: checks + again + line, run: `run${i}`, phases: { approval: 0, queue: line, again, checks },
      memory: i % 4 === 3 ? undefined : { vet: 1.1e9, test: (610 + wave * 9) * 1e6 },
      ran: i % 4 === 3 ? undefined : Object.fromEntries(Object.entries(ran).slice(i % 5 === 2 ? 2 : 0).map(([name, s]) => [name, s * (.8 + wave / 20) * (i === 12 ? 2.6 : 1) * (name === "test" && i < 14 ? 1.6 : 1)])) });
  }
  // Soak gets faster, and production hasn’t been checked lately.
  const passed = (n, seconds) => Array.from({ length: n }, (_, i) => ({ commit: String(i).padStart(40, "0"), time: minutes((n - i) * 24), seconds: seconds(i), memory: 24e7 }));
  const later = [{ stage: "soak", name: "soak", runs: passed(40, i => (i < 30 ? 134 : 81) + (i * 7) % 11 + (i === 17 ? 240 : 0)) }, { stage: "staging", name: "opens", runs: passed(28, i => 1.4 + (i * 7) % 11 / 10) }, { stage: "production", name: "opens", runs: [] }];
  const last = { fast: { format: { time: minutes(2) }, vet: { time: minutes(43) }, test: { time: minutes(14), failed: true } }, soak: { soak: { time: minutes(24) } }, staging: { opens: { time: minutes(24) } }, production: {} };
  return { landings: landings.reverse(), checks, later, last, failed: [
    { run: "r3", time: minutes(14), title: "Cache the price list", among: 3, checks: ["test"] }, { run: "r2", time: minutes(70), title: "Say which card was declined", among: 1, checks: ["vet", "test"] }] };
}
