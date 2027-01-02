// Where people can go from the top of the page. A section opens beside the river, which is
// always there. Every view belongs to one of them, so that the page says where somebody is.
import { below, write } from "./address.js";
import { icon } from "./parts/icon.js";
import { el } from "./words.js";
import { poolOf } from "./workers.js";

// has says which views are part of a section. What none of them has is about work on its way, which
// is the river. A section only shows if there is something in it, given the page, and opens says
// what that is.
const sections = [
  { name: "History", shortcut: "h", has: /^(main|quarantine|(stage|commit) .+)$/, opens: () => "main" },
  { name: "Releases", shortcut: "l", has: /^(environments|promote|(releases|rollback) .+)$/, opens: page => page.data.stages.some(s => s.environment) && "environments" },
  // What is off is what people want to know about.
  { name: "Speed", shortcut: "s", has: /^dial .+$/, opens: ({ measured }, show) => {
    if (show.startsWith("dial ")) return show;
    const d = measured.find(d => d.off) ?? measured.find(d => d.key === "wait") ?? measured[0];
    return d && `dial ${d.key}`;
  } },
  { name: "Tests", shortcut: "t", has: /^tests$/, opens: page => page.data.test_book && "tests" },
  { name: "Depot", shortcut: "d", has: /^depot$/, opens: page => page.data.depot?.length && "depot" },
  { name: "Workers", shortcut: "w", has: /^workers?( .+)?$/, opens: page => poolOf(page.data) && "workers" },
];

const river = { name: "River" };
const sectionOf = show => sections.find(s => s.has.test(show)) ?? river;

// Navigation and search offer the same sections, even when a project has no tests or deployments.
export function destinations(page, show = "") {
  return sections.map(s => ({ ...s, to: s.opens(page, show) })).filter(s => s.to);
}

// links draws them all, with the one that somebody is in marked. They are real links, so that
// one can be opened in another tab.
export function sectionsFor(page, show) {
  const here = sectionOf(show);
  return { name: here.name, links: destinations(page, show).map(s => {
    const { to } = s;
    const a = el("a", "", icon(s.name.toLowerCase()), s.name);
    a.href = below(write({ show: to, open: [], unfold: [] }));
    a.dataset.show = to;
    a.setAttribute("aria-keyshortcuts", s.shortcut);
    a.dataset.key = `section ${s.name}`;
    if (s.name === here.name) a.setAttribute("aria-current", "page");
    return a;
  }) };
}
