// @ts-check
// The state of a requested deployment, shared by the branch, lanes and reviews.
import { dot, line } from "./parts/line.js";
import { age, el, length, short, since } from "./words.js";

// Refusals never replace the latest accepted deployment.
export const lastDeployment = e => e?.promotions?.find(p => p.state !== "refused");
export const waiting = (data, stage) => data.asked?.find(a => a.stage === stage);

export function activeDeployment(e) {
  const p = lastDeployment(e);
  return p?.state === "deploying" && !p.ended ? p : undefined;
}

export const underWay = (data, s) => waiting(data, s.name) || activeDeployment(s.environment);

export function refusalNews(e) {
  const p = e?.promotions?.[0];
  if (p?.state !== "refused" || p.ended && since(p.ended) > 86400) return "";
  return `${short(p.commit)} was refused${p.why ? `: ${p.why}` : ""}.`;
}

// going says how the last promotion of a stage went, while that is news.
export function going(data, s) {
  const asked = waiting(data, s.name), p = lastDeployment(s.environment);
  if (asked) return `Promoting ${short(asked.commit)}: waiting for trib watch to pick it up.`;
  if (!p || p.ended && (p.state === "done" && !p.why || since(p.ended) > 86400)) return "";
  const what = { deploying: `Deploying ${short(p.commit)}, asked by ${p.by || "somebody"} ${age(since(p.time))} ago`, failed: `Deploying ${short(p.commit)} failed`, done: `${s.name} runs ${short(p.commit)}` }[p.state];
  return `${what}${p.why ? `: ${p.why}` : ""}.`;
}

// Each job has its own log, including jobs that run at the same time.
export function jobLink(name, url) {
  if (!/^https:\/\//.test(url ?? "")) return null;
  return Object.assign(el("a", "", name), { href: url });
}

export function deploymentJobs(p) {
  if (!p?.jobs?.length) return null;
  return el("ul", "jobs", ...p.jobs.map(j => {
    const active = j.state === "running" || j.state === "queued";
    const lost = active && p.ended;
    const look = lost ? "closed" : active ? "ready" : j.state === "failed" ? "trouble" : "closed";
    const seconds = j.started && (j.ended || !lost && j.state === "running") ? since(j.started) - (j.ended ? since(j.ended) : 0) : 0;
    return line("li", { sign: dot(look), title: jobLink(j.name, j.url) ?? j.name,
      by: [lost ? "last seen " + j.state : j.state, j.step, j.worker].filter(Boolean).join(" · "),
      time: seconds > 0 ? length(Math.round(seconds)) : "", loud: true });
  }));
}
