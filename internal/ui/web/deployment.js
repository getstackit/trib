// @ts-check
// The state of a requested deployment, shared by the branch, lanes and reviews.
import { age, short, since } from "./words.js";

export const last = e => e?.promotions?.[0];
export const waiting = (data, stage) => data.asked?.find(a => a.stage === stage);

export const underWay = (data, s) => waiting(data, s.name) || last(s.environment)?.ended === undefined && last(s.environment);

// going says how the last promotion of a stage went, while that is news.
export function going(data, s) {
  const asked = waiting(data, s.name), p = last(s.environment);
  if (asked) return `Promoting ${short(asked.commit)}: waiting for trib watch to pick it up.`;
  if (!p || p.ended && (p.state === "done" && !p.why || since(p.ended) > 86400)) return "";
  const what = { deploying: `Deploying ${short(p.commit)}, asked by ${p.by || "somebody"} ${age(since(p.time))} ago`, failed: `Deploying ${short(p.commit)} failed`, refused: `${short(p.commit)} was refused`, done: `${s.name} runs ${short(p.commit)}` }[p.state];
  return `${what}${p.why ? `: ${p.why}` : ""}.`;
}
