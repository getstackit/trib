// What away.json has.
import { ago, history, minutes, named } from "./project.js";

// missed is what away.json has for somebody who left three hours ago. A quiet one has only landings.
export function missed(quiet) {
  const landed = history().filter(c => c.ago < 180).map(({ sha, title, author, person, agents, ago }) => ({ commit: sha, title, author, person, agents, time: minutes(ago) }));
  const fixed = (title, by, back, landed, more) => ({ title, by, times: 1, conflict: true, back: minutes(back), landed: minutes(landed), ...more });
  return { from: minutes(180), to: ago(0), landed, paused: quiet ? [] : [{ from: minutes(121), to: minutes(93) }], hotfixes: quiet ? [] : [{ title: "Stop login from looping when cookies are blocked", stage: "production", time: minutes(101) }],
    fixed: quiet ? [] : [fixed("Sort search results by price when somebody asks for the cheapest", "Claude for kimtran", 60, 21, { times: 2 }), fixed("Keep the basket for a week", named.sam, 84, 45), fixed("Load product photos later, so that the first page opens on slow phones", "Codex for Ann Lindqvist", 140, 88, { times: 3, conflict: false })] };
}
