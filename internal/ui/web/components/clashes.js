// Finds class names that two style files use for different things. A rule for `.bar` in one file
// also changes whatever another file calls `bar`, and that shows only on the page.

// Names that files share on purpose, because they mean the same thing everywhere. Before adding
// one, look at what the rule in the other file does to yours. If that isn't wanted, use another name.
const shared = new Set(["bad", "chevron", "detail", "dot", "enter", "event", "facts", "failed", "fold", "go", "icon", "label", "line", "mark", "none", "pick", "piece", "running", "sha", "stats", "time", "waiting", "why"]);

// selectorsOf returns each selector of a style file by itself.
function* selectorsOf(css) {
  const rules = css.replace(/\/\*[^]*?\*\//g, "").replace(/@import[^;]*;/g, "");
  for (const [, before] of rules.matchAll(/([^{};]+)\{/g)) {
    if (before.trim().startsWith("@")) continue;
    let deep = 0, from = 0;
    for (let i = 0; i <= before.length; i++) {
      if ("([".includes(before[i] ?? " ")) deep++;
      else if (")]".includes(before[i] ?? " ")) deep--;
      else if (i === before.length || before[i] === "," && !deep) {
        yield before.slice(from, i).trim();
        from = i + 1;
      }
    }
  }
}

// A selector that begins with one class and nothing else, such as `.bar` or `.bar:hover > b`,
// counts wherever that class is. `#log .bar` and `.bar.wide` only count where somebody meant them.
const anywhere = /^\.([\w-]+)(?:::?[\w-]+(?:\((?:[^()]|\([^()]*\))*\))?)*(?=$|[\s>+~])/;

// clashes takes the text of each style file by its name. With only, it looks for clashes of that file.
export function clashes(sheets, { only, allowed = shared } = {}) {
  const uses = new Map();
  for (const [file, css] of Object.entries(sheets)) for (const selector of selectorsOf(css)) {
    const everywhere = selector.match(anywhere)?.[1];
    for (const [, name] of selector.replace(/"[^"]*"/g, "").matchAll(/\.([a-z_-][\w-]*)/gi)) {
      if (!uses.has(name)) uses.set(name, new Map());
      const files = uses.get(name);
      files.set(file, files.get(file) || name === everywhere);
    }
  }
  const found = [], met = new Set();
  for (const [name, files] of uses) {
    const owner = [...files].find(([, everywhere]) => everywhere)?.[0], other = [...files.keys()].find(f => f !== owner);
    if (!owner || !other || only && !files.has(only)) continue;
    met.add(name);
    if (!allowed.has(name)) found.push(`Repetition: ${owner} styles “.${name}” wherever it is, and ${other} uses that name too. Give one of them another name, or list it in clashes.js if both mean the same`);
  }
  if (!only) for (const name of allowed) if (!met.has(name)) found.push(`Repetition: no two style files share “.${name}” any more, so take it out of clashes.js`);
  return found;
}

// undrawn returns what the style files of the parts are for and no example shows. The check looks
// only at examples, so nothing would find what is wrong with it.
export function undrawn(sheets, drawn) {
  return Object.entries(sheets).filter(([file]) => file.startsWith("parts/")).flatMap(([file, css]) => {
    const names = new Set([...selectorsOf(css)].flatMap(s => [...s.replace(/"[^"]*"/g, "").matchAll(/\.([a-z_-][\w-]*)/gi)].map(([, name]) => name)));
    return [...names].filter(name => !drawn.has(name)).map(name => `Examples: no part on this page shows “.${name}” of ${file}. Add one in examples/, or take it out of the styles`);
  });
}

// sheetsAt gets the page's style files, in the order that page.css imports them. Those in styles/
// are one file here, because they make up the page together and share what they are about.
export async function sheetsAt(base) {
  const text = async path => (await fetch(new URL(path, base))).text();
  const paths = [...(await text("page.css")).matchAll(/^@import "(.+)";$/gm)].map(([, path]) => path);
  const files = await Promise.all(paths.map(async path => [path, await text(path)])), own = ([path]) => path.startsWith("styles/");
  return { "page.css": files.filter(own).map(([, css]) => css).join("\n"), ...Object.fromEntries(files.filter(f => !own(f))) };
}
