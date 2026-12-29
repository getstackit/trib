// Work of many sessions.
import { ago, checks, minutes, people, running } from "./project.js";
import { branch, busy, pull, request } from "./work.js";
import { crew, pool } from "./workers.js";

// sessionsAt is work of n sessions, of which plan puts some at each place in the river.
const verbs = ["Add", "Fix", "Speed up", "Test", "Rename", "Simplify", "Log", "Document"], things = ["the basket total", "search filters", "card errors", "the price list", "stock imports", "mail retries", "the login page", "address lookup", "refunds", "invoice exports", "gift cards", "the order history", "delivery slots"];

const sessionsAt = (n, plan) => busy((d, { queue: q }) => {
  let made = 0;
  const names = [...people, "jo", "max"].slice(0, n < 10 ? 2 : 6);
  Object.assign(q, { branches: [], requests: [] });
  d.batchChecks = {};
  const batch = (key, passed) => { d.batchChecks[key] = checks.map((name, i) => i < passed ? { name, state: "passed" } : running(name, 40)); };
  const put = (state, i, more = {}) => {
    const k = made++, title = `${verbs[(k * 5 + i) % 8]} ${things[(k * 3 + i) % 13]}`, name = `${state}/${k}`, author = names[(i * 7 + (i >> 3)) % names.length];
    const o = { agents: [{ name: "claude-code", session: `01a2b3c4-${String(i).padStart(3, "0")}f7e` }], lines: [20, 80, 160, 900, 30][k % 5], folders: [things[i % 13].split(" ").at(-1)], ...more };
    if (state === "draft") q.branches.push(branch(name, title, author, o));
    else if (state === "review") q.branches.push(branch(name, title, author, { ...o, pull: pull(100 + k, title, "review") }));
    else q.requests.push(request(name, title, author, state, { ...state === "waiting" ? { passed: k % 3 ? checks : ["format"] } : state === "returned" ? { why: "test failed", checks: ["test"], since: minutes(3 + k) } : {}, ...o }));
    return name;
  };
  plan(put, batch);
  q.worker.pool = pool(crew(n < 10 ? 2 : 12));
});

export const fewSessions = () => sessionsAt(4, (put, batch) => {
  const low = put("checking", 1, { since: ago(70) });
  put("draft", 0, { on: low });
  batch("r1", 2);
  batch("r2", 1);
  put("checking", 2, { run: "r1", among: 1, since: ago(300) });
  put("waiting", 3, { on: put("checking", 3, { run: "r2", among: 1, since: ago(200) }) });
});

// Four of them do a lot, and the others have a piece or two each.
export const manySessions = () => sessionsAt(100, (put, batch) => {
  const large = [5, 23, 41, 77], seen = new Set();
  const each = (state, all, more) => all.forEach((i, k) => { seen.add(i); put(state, i, more?.(k)); });
  each("draft", [...Array.from({ length: 48 }, (_, i) => i * 2), ...large, 23, 77]);
  each("returned", [5, 12, 30, 58, 41]);
  each("review", [66, 77, 9]);
  each("waiting", [...Array.from({ length: 26 }, (_, i) => i * 2 + 1), 5, 41, 77]);
  for (const [k, run] of ["r1", "r2", "r3"].entries()) {
    batch(run, 2 - k);
    each("checking", Array.from({ length: 8 }, (_, i) => i === 3 ? large[k] : 53 + (k * 8 + i) * 2 % 47), () => ({ run, among: 8, since: ago(280 - 90 * k) }));
  }
  each("checking", Array.from({ length: 9 }, (_, i) => i === 4 ? 23 : 60 + i * 3), () => ({ since: ago(95) }));
  each("draft", Array.from({ length: 100 }, (_, i) => i).filter(i => !seen.has(i)));
});
