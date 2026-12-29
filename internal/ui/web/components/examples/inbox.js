import { strandedFixes } from "../../hotfixes.js";
import { idOf as askedOf, inbox, newOf } from "../../inbox.js";
import { needs, piecesOf } from "../../work.js";
import { ago, busy, states, toReview } from "../samples.js";
import { listed } from "./tools.js";

const attention = (data, opened = () => []) => () => {
  const d = data(), stranded = strandedFixes(d);
  const wanted = [...stranded, ...needs(d, piecesOf(d))];
  return listed(inbox(wanted, newOf(wanted, opened(wanted).map(askedOf))));
};

const manyLeft = () => busy((d, { queue }) => { for (const r of queue.requests) if (r.state === "returned") r.since = ago(20000); queue.branches.push(...toReview()); });

export default {
  name: "Inbox",
  about: "What only a person can move on. The biggest blocker comes first. What somebody opened in this browser is quieter.",
  code: "inbox.js",
  examples: [
    ["Only flaky checks", attention(states.current)],
    ["A few", attention(states.busy)],
    ["Many", attention(manyLeft)],
    ["A hotfix that can’t get into main", attention(states.hotfixStuck)],
    ["A flaky check, after all the rest", attention(states.flaky)],
    ["Pointed at in the river", () => {
      const box = attention(states.busy)();
      box.querySelector(".go[data-work]").classList.add("pointed");
      return box;
    }],
    ["One of them was opened", attention(states.busy, all => all.slice(0, 1))],
    ["Empty", attention(states.healthy)],
  ],
};
