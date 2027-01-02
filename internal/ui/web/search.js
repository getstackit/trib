// A project can be the open dashboard or one of the snapshots on the Projects page.
import { write } from "./address.js";
import { dialsOf } from "./dials.js";
import { matcher } from "./lists.js";
import { destinations } from "./sections.js";
import { closedOf, piecesOf, upperOf } from "./work.js";
import { short } from "./words.js";

export function snapshot(data) {
  const pieces = piecesOf(data);
  return { data, pieces, measured: dialsOf(data), upper: upperOf(data, pieces) };
}

function pages(page) {
  const { data, measured, upper } = page;
  return [
    ["River", "events", "river"],
    ["Events", "events", "history", "all"],
    ...destinations(page, page.view?.show).map(s => [s.name, s.to, s.name.toLowerCase()]),
    ...upper.map(s => [s.name, s.key, "branch"]),
    ...data.stages.map(s => [s.name, "stage " + s.name, "history"]),
    ...measured.map(d => [d.name, "dial " + d.key, "speed"]),
  ];
}

// Keep the project's name in the match so "shop history" leads straight there.
export function matchesIn(name, base, page, text) {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  const results = [];
  function add(group, label, icon, show, piece, feed) {
    const path = write({ show, feed, open: piece ? ["piece " + piece] : [], unfold: [] });
    results.push({ group, label, icon, name, href: new URL(path, base).href, show: feed ? null : show, piece });
  }
  for (const [title, to, icon, feed] of pages(page)) {
    const label = title.toLowerCase(), project = name.toLowerCase();
    if (words.every(w => label.includes(w) || project.includes(w)) && (!words.length || words.some(w => label.includes(w))))
      add("Pages", title, icon, to, null, feed);
  }
  const match = matcher(text);
  if (!match) return results;
  const work = [...page.upper, { key: "drafts", pieces: closedOf(page.pieces) }];
  for (const s of work) {
    for (const p of s.pieces.filter(match).slice(0, 4)) add("Work", p.title || p.name, "branch", s.key, p.name);
  }
  for (const c of page.data.commits.filter(match).slice(0, 4)) add("Commits", c.title || short(c.sha), "commit", "commit " + c.sha);
  return results;
}

export function eventMatches(name, base, events) {
  return events.slice(0, 4).map(e => ({
    group: "Events", name, label: e.text || e.title || e.kind, icon: "history",
    href: new URL("events?find=n:" + e.n, base).href,
  }));
}

// Search other projects only after typing pauses. Limit outstanding requests on large hosts.
export async function across(projects, text, signal, receive, cache) {
  const todo = projects.filter(p => !p.problem).values();
  async function read(url) {
    const response = await fetch(url, { signal: AbortSignal.any([signal, AbortSignal.timeout(10000)]) });
    if (!response.ok) throw new Error(response.status);
    return response.json();
  }
  async function next() {
    for (const { name, base, data } of todo) {
      if (signal.aborted) return;
      let results = [], failed = false;
      try {
        if (!cache.has(name)) {
          const status = data ?? await read(new URL("status.json", base));
          if (signal.aborted) return;
          if (status.stages) cache.set(name, snapshot(status));
        }
        if (cache.has(name)) results = matchesIn(name, base, cache.get(name), text);
        else failed = true;
      } catch { failed = true; }
      if (signal.aborted) return;
      try {
        const reply = await read(new URL("events.json?" + new URLSearchParams({ find: text }), base));
        results.push(...eventMatches(name, base, reply.events));
      } catch { failed = true; }
      if (!signal.aborted) receive(results, failed);
    }
  }
  await Promise.all([next(), next(), next()]);
}
