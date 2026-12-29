// What away.json has.
import { ago, minutes, sha, snapshot } from "./project.js";

// missed is what away.json has for somebody who left three hours ago. A quiet one has only landings.
export function missed(quiet) {
  const agents = ["claude-code", "codex", "claude-code"], landed = snapshot().commits.flatMap((c, i) => [0, 1].map(n => ({ commit: n ? sha() : c.sha, title: n ? `Test: ${c.title}` : c.title, author: c.author, person: c.author, time: minutes(9 + i * 12 + n),
    ...i % 4 === 3 ? {} : { agents: [{ name: agents[i % 3], session: `s${i % 11}` }] } })));
  const fixed = (title, by, back, landed, more) => ({ title, by, times: 1, conflict: true, back: minutes(back), landed: minutes(landed), ...more });
  return { from: minutes(180), to: ago(0), landed, paused: quiet ? [] : [{ from: minutes(121), to: minutes(93) }], hotfixes: quiet ? [] : [{ title: "Stop login from looping", stage: "production", time: minutes(101) }],
    fixed: quiet ? [] : [fixed("Sort search results by price", "Claude for Kim", 60, 21, { times: 2 }), fixed("Keep the basket for a week", "sam", 84, 45), fixed("Load product photos later", "Codex for Ann", 140, 88, { times: 3, conflict: false })] };
}
