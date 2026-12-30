// Shows every part of the page by itself, with made-up reports from samples.js. All of it is
// drawn by the code and the style sheet of the page, so what is here is what people get.
//
// To add something, give it a file in examples/ and a line below. An example has a name and a
// function that draws it: it returns nodes, or puts them in the box that it is given if it has to
// measure them.
import { colorLevels } from "../river.js";
import { el } from "../words.js";
import { clashes, undrawn } from "./clashes.js";
import { faultsOf, filled, report, styleFaults } from "./design.js";
import { uses } from "./examples/colors.js";
import { css, files, imported, sheet, sheets } from "./examples/tools.js";
import { snapshot, states } from "./samples.js";

// The files in examples/, in the order that people see them.
const listed = [
  ["Basics", [
    "colors",
    "text",
    "gaps",
    "corners",
    "buttons",
    "fields",
    "line",
    "folded-text",
    "icons",
    "checks",
  ]],
  ["Top of the page", [
    "header",
    "link-to-the-inbox",
    "sections",
    "river-key",
    "notices",
    "headline",
    "while-you-were-away",
    "dials",
    "a-dial-explained",
    "behind-a-dial",
    "environments",
    "promote",
    "inbox",
  ]],
  ["River", [
    "dots",
    "river",
    "rows-of-the-river",
    "branch-and-stages",
    "workers",
  ]],
  ["Lists", [
    "work",
    "landing-run",
    "groups",
    "history",
    "message",
    "events",
    "worker-list",
    "output-of-a-check",
    "size-of-a-change",
    "code",
    "charts",
    "dropdown",
    "account",
    "promotion-review",
    "releases",
    "rolling-back",
    "single-tests",
    "timings",
  ]],
];
const components = await Promise.all(listed.map(async ([title, names]) => [title, await Promise.all(names.map(async name => (await import(`./examples/${name}.js`)).default))]));

const alone = new CSSStyleSheet();
alone.replaceSync(".alone > :first-child:not(#output) { margin-top: 0; } .alone > :is(#state:not(.bad), #away) { padding-top: 0; border-top: 0; } .alone > #pane > #list > :first-child > :first-child { margin-top: 0; }");

const settings = new URLSearchParams(location.search), chosen = { theme: settings.get("theme") ?? "", width: settings.get("width") ?? "" };
const checking = settings.has("check"), faults = [];
// The style sheet of the page knows some ids, such as work.
const idOf = name => `about-${name.toLowerCase().replaceAll(" ", "-")}`;

function example([name, make]) {
  const frames = el("div", "frames"), node = el("figure", "example", name ? el("figcaption", "", name) : null, frames);
  return [node, async () => {
    for (const theme of chosen.theme === "both" ? ["light", "dark"] : [chosen.theme]) {
      const frame = el("div", `frame ${theme}`.trim()), root = frame.attachShadow({ mode: "open" }), box = el("div", "");
      root.adoptedStyleSheets = [...sheets, alone];
      root.append(box);
      // What is above a part on the page isn’t here, so neither is the gap to it.
      box.className = "alone";
      frames.append(frame);
      try {
        const made = await make(box);
        if (made) box.append(made);
        for (const n of box.querySelectorAll("[class]")) for (const name of n.classList) drawn.add(name);
        if (checking) faults.push(...[...faultsOf(box), ...filled(box)].map(f => `${node.closest("section").id.slice(6)}, ${name || "example"}: ${f}`));
      } catch (err) {
        console.error(name, err);
        faults.push(`${name}: this can’t be drawn: ${err.message}`);
        frame.replaceWith(el("p", "failure", `This can’t be drawn: ${err.message}`));
      }
    }
  }];
}

// People look at one part at a time. The check, and whoever picks Everything, get all of them.
function shown() {
  const all = components.flatMap(([, of]) => of), asked = decodeURIComponent(location.hash.slice(1));
  if (checking || asked === "everything") return all;
  return [all.find(c => idOf(c.name) === asked) ?? all[0]];
}

const drawn = new Set(); // the classes in all examples so far
let drawing = 0;
async function draw() {
  const mine = ++drawing, main = document.querySelector("main");
  document.documentElement.className = [chosen.theme, chosen.width].join(" ").trim();
  for (const b of document.querySelectorAll(".choices button")) b.setAttribute("aria-pressed", String(chosen[b.parentElement.dataset.choice] === b.value));
  const later = [], sections = [];
  for (const c of shown()) {
    const node = el("section", "component", el("h2", "", c.name), el("p", "", c.about ?? "", c.about && c.code ? " " : "", c.code ? el("code", "", c.code) : null));
    node.id = idOf(c.name);
    const examples = el("div", c.narrow ? "examples narrow" : "examples");
    node.append(examples);
    for (const e of c.examples ?? []) {
      const [figure, fill] = example(e);
      examples.append(figure);
      later.push(fill);
    }
    c.draw?.(node);
    sections.push(node);
  }
  main.replaceChildren(...sections);
  for (const a of document.querySelectorAll("nav a[href^='#']")) a.setAttribute("aria-current", String(decodeURIComponent(a.hash) === location.hash || !location.hash && a.hash === `#${sections[0].id}`));
  // One after the other, because the parts of the page share what people look at.
  for (const fill of later) {
    if (mine !== drawing) return;
    await fill();
    if (checking) document.documentElement.dataset.reached = later.indexOf(fill) + 1; // for browser_test.go
  }
  document.documentElement.dataset.drawn = mine;
}

colorLevels(document.documentElement, snapshot().stages);
const called = name => name.replace(/[A-Z]/g, c => ` ${c.toLowerCase()}`);
document.querySelector("nav").append(Object.assign(el("a", "", "Everything"), { href: "#everything" }), ...components.flatMap(([title, of]) => [el("h2", "", title), ...of.map(c => Object.assign(el("a", "", c.name), { href: `#${idOf(c.name)}` }))]),
  el("h2", "", "Whole page"), ...Object.keys(states).map(name => Object.assign(el("a", "", called(name).replace(/^./, c => c.toUpperCase())), { href: `whole.html?state=${name}` })));
document.querySelector("header").addEventListener("click", e => {
  const b = e.target.closest(".choices button");
  if (!b) return;
  chosen[b.parentElement.dataset.choice] = b.value;
  const said = String(new URLSearchParams(Object.entries(chosen).filter(([, value]) => value)));
  history.replaceState(null, "", `${location.pathname}${said && `?${said}`}${location.hash}`);
  draw();
});
// On a phone the list of parts is above the one that was picked.
const toPart = () => { if (location.hash) document.querySelector("main").scrollIntoView(); };
await draw();
toPart();
if (checking) {
  const root = sheet.cssRules[0].style, unnamed = [...root].filter(n => n.startsWith("--") && root.getPropertyValue(n).includes("light-dark(") && !uses[n.slice(2)]);
  report([...faults, ...styleFaults([...imported, css]), ...clashes(files), ...undrawn(files, drawn), ...unnamed.map(n => `Repetition: ${n} is a color, and Colors on this page doesn’t say what for`)]);
}
addEventListener("hashchange", async () => {
  await draw();
  toPart();
});
