// Measures what is drawn against the four things that the design rests on, see AGENTS.md. It
// looks at what the browser made of it, so it also finds what comes from two rules together.
import { el } from "../words.js";

// The test brings its own fonts. Words have another width until those are here.
await Promise.all([...document.fonts].map(font => font.load()));

const readable = 4.5, seen = 3, near = .75;

const canvas = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
const known = new Map();
function paint(color) {
  if (!known.has(color)) {
    canvas.clearRect(0, 0, 1, 1);
    canvas.fillStyle = color;
    canvas.fillRect(0, 0, 1, 1);
    known.set(color, [...canvas.getImageData(0, 0, 1, 1).data]);
  }
  return known.get(color);
}
const over = ([r, g, b, a], under) => [r, g, b].map((v, i) => v * a / 255 + under[i] * (1 - a / 255));
const light = color => {
  const [r, g, b] = color.map(v => (v /= 255) <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4);
  return .2126 * r + .7152 * g + .0722 * b;
};
export function contrast(a, b) {
  const [dark, bright] = [light(a), light(b)].sort((x, y) => x - y);
  return (bright + .05) / (dark + .05);
}

const above = node => node.parentElement ?? node.getRootNode().host;

// behind returns the color that a node is on.
function behind(node) {
  if (!node) return [255, 255, 255];
  const color = paint(getComputedStyle(node).backgroundColor);
  return color[3] === 255 ? color.slice(0, 3) : over(color, behind(above(node)));
}

const shown = node => node.checkVisibility({ visibilityProperty: true }) && node.getClientRects().length > 0;
const called = node => `“${(node.innerText || node.value || node.placeholder || node.id || node.className).trim().replace(/\s+/g, " ").slice(0, 40)}”`;
const times = n => `${n.toFixed(1)}:1`;
const px = n => `${Math.round(n * 10) / 10}px`;

function* texts(root) {
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walk.nextNode()) {
    const node = walk.currentNode.parentElement;
    if (walk.currentNode.data.trim() && !node.closest("svg, option, script, style, noscript") && shown(node)) yield node;
  }
}

function contrasts(root) {
  const found = [];
  for (const node of new Set(texts(root))) {
    const back = behind(node), is = contrast(over(paint(getComputedStyle(node).color), back), back);
    const needs = node.closest("[aria-hidden=true]") ? seen : readable; // a sign, beside words that say the same
    if (is < needs) found.push(`Contrast: ${called(node)} has ${times(is)} with what is behind it, and needs ${times(needs)}`);
  }
  for (const node of root.querySelectorAll(".plot .spot, .gauges .length i, .gauge .range, .gauge .needle, .share, .key i")) {
    if (!shown(node)) continue;
    const style = getComputedStyle(node), back = behind(above(node)), color = paint(style.backgroundColor).slice();
    color[3] *= Number(style.opacity);
    let is = contrast(over(color, back), back);
    // Open points and striped bars have a contrasting edge in place of a solid fill.
    if (parseFloat(style.borderTopWidth)) is = Math.max(is, contrast(over(paint(style.borderTopColor), back), back));
    if (parseFloat(style.outlineWidth)) is = Math.max(is, contrast(over(paint(style.outlineColor), back), back));
    if (is < seen) { found.push(`Contrast: a chart mark (${node.className}) has ${times(is)} against the plot and needs ${times(seen)}`); break; }
  }
  for (const node of controls(root)) {
    if (getComputedStyle(node).borderTopStyle === "none") continue; // it looks like a link
    const back = behind(above(node)), style = getComputedStyle(node);
    const is = Math.max(contrast(over(paint(style.borderTopColor), back), back), contrast(behind(node), back));
    if (is < seen) found.push(`Contrast: the edge of ${called(node)} has ${times(is)}, and what people can press or type in needs ${times(seen)}`);
  }
  return found;
}

const controls = root => [...root.querySelectorAll(".go, input, select")].filter(shown);

function repetition(root) {
  const style = getComputedStyle(root), of = name => parseFloat(style.getPropertyValue(name)) * (style.getPropertyValue(name).trim().endsWith("rem") ? 16 : 1);
  const sizes = ["--title", "--view", "--head", "--body", "--text", "--decision", "--small", "--label"].map(of), odd = new Map();
  for (const node of texts(root)) {
    const size = parseFloat(getComputedStyle(node).fontSize);
    if (!sizes.some(s => Math.abs(s - size) < .1)) odd.set(size, node);
  }
  return [...[...odd].map(([size, node]) => `Repetition: ${called(node)} is ${px(size)} high, and text is one of ${sizes.map(px).join(", ")}`),
    ...controls(root).map(n => [n, parseFloat(getComputedStyle(n).getPropertyValue("--press-height"))]).filter(([n, high]) => Math.abs(n.offsetHeight - high) > near).map(([n, high]) => `Repetition: ${called(n)} is ${px(n.offsetHeight)} high, and buttons and fields there are ${px(high)}`)];
}

// What stands at the same place in every list, and where that is taken from.
const edges = [
  ["dots", ".line > .dot", box => (box.left + box.right) / 2],
  ["titles", ":not(.change) > .line > .title", box => box.left],
  ["times", ".line > .time, #rows .time", box => box.right],
];

// The events are in a panel of their own, unless they are the sheet of a phone.
function panelOf() {
  const events = document.getElementById("events");
  return events && shown(events) && document.documentElement.classList.contains("paneled") ? events : null;
}

function alignment(root) {
  const found = [], panel = panelOf(), areaOf = node => node.closest(".drawer") ?? (panel?.contains(node) ? panel : null);
  for (const [what, where, edge] of edges) for (const area of [null, ...panel ? [panel] : [], ...root.querySelectorAll(".drawer")]) {
    const at = [...root.querySelectorAll(where)].filter(n => shown(n) && areaOf(n) === area).map(node => [edge(node.getBoundingClientRect()), node]);
    const odd = at.find(([x]) => Math.abs(x - at[0][0]) > near);
    if (odd) found.push(`Alignment: the ${what} of ${called(at[0][1].closest("li, details, .piece, .row") ?? at[0][1])} and ${called(odd[1].closest("li, details, .piece, .row") ?? odd[1])} are ${px(Math.abs(odd[0] - at[0][0]))} apart`);
  }
  for (const node of [...root.querySelectorAll(".line")].filter(shown)) {
    const boxes = [...node.children].map(n => [n, n.getBoundingClientRect()]);
    const pair = boxes.flatMap((a, i) => boxes.slice(i + 1).map(b => [a, b])).find(([[, a], [, b]]) =>
      Math.min(a.right, b.right) - Math.max(a.left, b.left) > near && Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > near);
    if (pair) found.push(`Alignment: ${called(pair[1][0])} covers a part of ${called(pair[0][0])}`);
    // An inset highlight paints inside the row without changing any child's box.
    const action = boxes.find(([n]) => n.matches(".go") && shown(n));
    if (action && getComputedStyle(node).boxShadow.includes("inset")) {
      const [button, b] = action, row = node.getBoundingClientRect();
      const gap = Math.min(b.left - row.left, row.right - b.right, b.top - row.top, row.bottom - b.bottom);
      const space = parseFloat(getComputedStyle(node).getPropertyValue("--near")) * 16;
      if (gap < space - near) found.push(`Alignment: ${called(button)} is ${px(gap)} from the row highlight and needs ${px(space)}`);
    }
  }
  const stages = [...root.querySelectorAll(".tags .label")].filter(shown);
  for (const stage of stages) {
    const height = parseFloat(getComputedStyle(stage).getPropertyValue("--stage-height"));
    if (stage.offsetHeight !== height) found.push(`Alignment: ${called(stage)} has to be ${px(height)} tall to line up with its path`);
  }
  // Numbers in a chart can't be read below its dots.
  for (const plot of [...root.querySelectorAll(".plot")].filter(shown)) {
    const words = [...plot.querySelectorAll(".rule")].map(n => { const r = document.createRange(); r.selectNodeContents(n); return [n, r.getBoundingClientRect()]; });
    const hidden = [...plot.querySelectorAll(".spot")].map(n => n.getBoundingClientRect()).flatMap(b => words.filter(([, w]) => b.left < w.right && b.right > w.left && b.top < w.bottom && b.bottom > w.top))[0];
    if (hidden) found.push(`Alignment: a dot covers ${called(hidden[0])} in a chart`);
  }
  if (root.scrollWidth > root.clientWidth + near) found.push(`Alignment: it is ${px(root.scrollWidth - root.clientWidth)} wider than the room for it`);
  return found;
}

// A heading belongs to what is below it, so it has to be closer to that.
function positioning(root) {
  const found = [], box = node => node.getBoundingClientRect(), beside = (node, step) => {
    for (let n = node[step]; n; n = n[step]) if (shown(n) && box(n).height > 0) return n;
  };
  for (const node of [...root.querySelectorAll("#list > :is(h2, h3), #happened > h3")].filter(shown)) {
    const before = beside(node, "previousElementSibling"), after = beside(node, "nextElementSibling");
    if (!before || !after || before.matches("h2, h3")) continue;
    const range = document.createRange();
    range.selectNodeContents(node);
    const own = range.getBoundingClientRect(), up = own.top - box(before).bottom, down = box(after).top - own.bottom;
    if (up <= down) found.push(`Positioning: ${called(node)} is ${px(up)} below what is before it and ${px(down)} above what it is about`);
  }
  return found;
}

// Two links without room between them read as one word, and a finger hits the wrong one.
function touching(root) {
  const found = [], apart = 4, pressed = [...root.querySelectorAll("a, button, summary")].filter(n => shown(n) && !n.closest("svg") && !n.querySelector("a, button, input, select"));
  const boxOf = node => { // of the words, since what is around them in a button is room
    const own = node.getBoundingClientRect(), walk = document.createTreeWalker(node, NodeFilter.SHOW_TEXT), found = [];
    while (walk.nextNode()) {
      const range = document.createRange();
      range.selectNodeContents(walk.currentNode);
      if (walk.currentNode.data.trim()) found.push(...[...range.getClientRects()].map(r => ({ top: r.top, bottom: r.bottom, height: r.height, left: Math.max(r.left, own.left), right: Math.min(r.right, own.right) })).filter(r => r.right > r.left));
    }
    return found;
  };
  const nearby = (a, b) => a.parentElement === b.parentElement || a.parentElement.parentElement === b.parentElement.parentElement;
  const boxes = pressed.flatMap(node => boxOf(node).map(box => [node, box])).sort((a, b) => a[1].left - b[1].left);
  for (const [i, [node, a]] of boxes.entries()) for (const [other, b] of boxes.slice(i + 1)) {
    if (b.left - a.right >= apart) break;
    if (other === node || !nearby(node, other) || Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) < Math.min(a.height, b.height) / 2) continue;
    if (b.left - a.right > -apart) found.push(`Positioning: ${called(node)} and ${called(other)} are ${px(b.left - a.right)} apart, and people press either`);
  }
  return found;
}

// Text that doesn't fit ends in “…”, or people take what is left of it for all of it.
function cutOff(root) {
  const found = [];
  for (const node of new Set(texts(root))) {
    const range = document.createRange();
    range.selectNodeContents(node);
    const is = range.getBoundingClientRect();
    for (let box = node; box && box !== document.body; box = above(box)) {
      const style = getComputedStyle(box);
      if (style.overflowX !== "hidden" && style.overflowX !== "clip") { if (style.overflowX === "auto" || style.overflowX === "scroll") break; continue; }
      if (style.textOverflow === "ellipsis" || style.webkitLineClamp !== "none") break;
      const at = box.getBoundingClientRect(), lost = Math.max(is.right - at.right, at.left - is.left, is.bottom - at.bottom, at.top - is.top);
      if (lost > 2 && at.width > 1) found.push(`Alignment: ${called(node)} is cut off by ${px(lost)}, without a sign that there is more`);
      break;
    }
  }
  return found;
}

// groundOf returns what is drawn behind a row that is picked, pointed at or reached with the
// keyboard: its color, its shadow, and how far it goes with the ring around the row.
function groundOf(row) {
  const own = getComputedStyle(row), before = getComputedStyle(row, "::before"), box = row.getBoundingClientRect();
  const painted = s => paint(s.backgroundColor)[3] > 0 || s.boxShadow !== "none";
  const inside = before.content !== "none" && painted(before), ring = own.outlineStyle === "none" ? 0 : Math.max(0, parseFloat(own.outlineWidth) + parseFloat(own.outlineOffset));
  if (!inside && !painted(own) && !ring) return null;
  const style = inside ? before : own, [top, bottom] = inside ? [parseFloat(before.top), parseFloat(before.bottom)] : [0, 0];
  return { row, color: paint(style.backgroundColor), shadow: style.boxShadow, top: box.top + (ring ? Math.min(top, -ring) : top), bottom: box.bottom - (ring ? Math.min(bottom, -ring) : bottom) };
}

// The river runs through its rows, and what is behind one of them must not hide it or the next row.
function rowsOf(root) {
  const found = [], apart = 2, visible = 1.07, back = behind(root);
  const probe = root.appendChild(el("i", ""));
  probe.style.color = "var(--shoal)";
  const water = over(paint(getComputedStyle(probe).color), back);
  probe.remove();
  for (const kind of [".band", ".commit"]) {
    const grounds = [...root.querySelectorAll(kind)].filter(shown).map(groundOf).filter(Boolean);
    for (const [i, g] of grounds.entries()) {
      const next = grounds[i + 1], gap = next && next.top - g.bottom;
      if (next && gap < apart - near) found.push(`Positioning: what is behind ${called(g.row)} is ${px(gap)} from what is behind ${called(next.row)}, and needs ${px(apart)}`);
      const is = contrast(water, over(g.color, back));
      if (kind === ".band" && g.color[3] && is < visible) found.push(`Contrast: the river has ${is.toFixed(2)}:1 with what is behind ${called(g.row)}, so it disappears there. It needs ${visible}:1`);
      const [, x, y] = g.shadow.match(/(-?[\d.]+)px (-?[\d.]+)px .*inset/) ?? [];
      if (Number(x) || Number(y)) found.push(`Repetition: ${called(g.row)} has a bar at one side, and what is picked has an edge all around`);
    }
  }
  return found;
}

export const faultsOf = root => [...contrasts(root), ...repetition(root), ...alignment(root), ...positioning(root), ...touching(root), ...cutOff(root), ...rowsOf(root)];

// filled looks for buttons that look like a promotion. On this page only that is a filled button,
// so that nobody takes something else for it. Projects of trib host have none.
export function filled(root) {
  const probe = root.appendChild(el("i", ""));
  probe.style.color = "var(--press)";
  const press = String(paint(getComputedStyle(probe).color));
  probe.remove();
  return [...root.querySelectorAll("button, a, .go")].filter(n => shown(n) && !n.matches("[data-do=yes]") && String(paint(getComputedStyle(n).backgroundColor)) === press)
    .map(n => `Repetition: ${called(n)} is a filled button, and only a promotion is one`);
}

// calmFaults is for a page on which nothing is broken, so nothing there may say so in red.
export function calmFaults(root) {
  const probe = root.appendChild(el("i", ""));
  probe.style.color = "var(--bad)";
  const red = String(paint(getComputedStyle(probe).color));
  probe.remove();
  return [...new Set(texts(root))].filter(n => String(paint(getComputedStyle(n).color)) === red).map(n => `Contrast: ${called(n)} is red, and nothing is broken now`);
}

// pageFaults is about what only the whole page has: its sections and its columns.
export function pageFaults() {
  const $ = id => document.getElementById(id), found = [], style = getComputedStyle(document.documentElement);
  const gap = name => parseFloat(style.getPropertyValue(name)) * 16, box = node => node.getBoundingClientRect();
  const wide = matchMedia("(min-width: 900px)").matches;
  const sections = (wide ? ["offers", "pane"] : []).map($).filter(n => shown(n) && box(n).height > 0);
  sections.slice(1).forEach((node, i) => {
    const is = box(node).top + parseFloat(getComputedStyle(node).paddingTop) - box(sections[i]).bottom, should = gap("--apart");
    if (Math.abs(is - should) > near) found.push(`Positioning: #${node.id} is ${px(is)} below #${sections[i].id}, and that is ${px(should)}`);
  });
  // The river is the main view, so a phone shows its start at once, whatever is above it. The font of this check is wide.
  const river = $("flow"), lowest = .8;
  if (!wide && shown(river) && box(river).top + scrollY > lowest * innerHeight) found.push(`Positioning: the river starts ${px(box(river).top + scrollY)} down, and has to within ${px(lowest * innerHeight)}`);
  // What is in the header, and doesn't fit beside the sections.
  const bar = [...document.querySelectorAll("header > :not(.side), .side > :not(#sections, .pop), #sections > *")].filter(shown);
  for (const [i, node] of bar.entries()) {
    const a = box(node), hit = bar.slice(i + 1).find(n => { const b = box(n); return Math.min(a.right, b.right) - Math.max(a.left, b.left) > near && Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > near; });
    if (hit) found.push(`Alignment: ${called(hit)} covers a part of ${called(node)} in the header`);
  }
  const first = $("key"), beside = sections[0]?.querySelector("h2");
  if (shown(river) && !shown(first)) found.push("The River key is missing");
  if (wide && shown(first) && beside) {
    const firstLine = node => { const range = document.createRange(); range.selectNodeContents(node); return range.getClientRects()[0]; };
    const middleOf = b => (b.top + b.bottom) / 2, middle = node => middleOf(node === first ? box(node) : firstLine(node)), heads = [first, beside].map(middle);
    const off = Math.max(...heads) - Math.min(...heads);
    if (off > 2) found.push(`Alignment: the columns start ${px(off)} apart`);
  }
  return found;
}

// styleFaults looks at the style sheets themselves. Colors and gaps have names, so that the same
// thing looks the same everywhere. Up to 5px is for what only the eye can place, like a dot
// beside its text, and a negative gap takes back one that is there already.
export function styleFaults(sheets) {
  const found = [], finest = 5;
  for (const text of sheets) {
    const rules = text.replace(/\/\*[^]*?\*\//g, "").replace(/:root \{[^}]*\}/g, "");
    for (const [, rule, body] of rules.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
      const color = body.match(/#[\da-f]{3,8}\b|light-dark\(/i);
      if (color) found.push(`Repetition: “${rule.trim()}” has a color without a name. Those are at the top of page.css`);
      for (const [, name, value] of body.matchAll(/(?:^|[;\s])((?:margin|(?:row-|column-)?gap)[a-z-]*):([^;]+)/g)) {
        const odd = [...value.matchAll(/(?<![\w.-])(\d*\.?\d+)(rem|px)/g)].find(([, n, unit]) => n * (unit === "rem" ? 16 : 1) > finest);
        if (odd) found.push(`Positioning: ${name} of “${rule.trim()}” is ${odd[0]}. Use one of the gaps at the top of page.css`);
      }
    }
  }
  return found;
}

// report puts what was found on the page, where the test in internal/server/design and people read it.
export function report(faults) {
  const list = el("ul", "", ...faults.map(f => el("li", "", f)));
  list.id = "faults";
  document.body.prepend(list);
  document.documentElement.dataset.faults = faults.length;
}
