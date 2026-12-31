// Draws the river as a whole: the dots of all work on its water, the names of the stretches
// beside them, and the branch below with its stages.
import { dot, drawFlow } from "./flow.js";
import { inOrder, layout, reach } from "./geometry.js";
import { checksText } from "./parts/checks.js";
import { line } from "./parts/line.js";
import { sign } from "./groups.js";
import { lanesOf } from "./lanes.js";
import { matcher } from "./lists.js";
import { foldLabels, logLine, rowsOf } from "./log.js";
import { put } from "./parts.js";
import { view } from "./view.js";
import { holder, sizeOf } from "./work.js";
import { places } from "./workers.js";
import { age, el, plural, since } from "./words.js";

const title = b => el("b", "", b.name, el("span", "number", ` ${b.pieces.length}${b.elapsed ? ` · ${b.elapsed}` : ""}`));

// Use the same marks as the river so the key follows changes to their appearance.
export function riverKey(box) {
  const example = (piece, text) => {
    const mark = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    mark.setAttribute("viewBox", "-9 -9 18 18");
    mark.setAttribute("aria-hidden", "true");
    mark.append(dot({ lines: 900, ...piece }));
    return el("li", "", mark, text);
  };
  box.querySelector("ul").replaceChildren(
    example({ state: "draft" }, "Work in progress"),
    example({ state: "ready" }, "Queued"),
    example({ state: "checking", ring: { passed: 2, of: 3 } }, "The ring fills as checks pass"),
    example({ state: "back", trouble: true }, "Failed check or conflict"),
    example({ state: "ready", first: true }, "Put first"),
    example({ state: "ready", mends: true }, "Hotfix"),
    el("li", "", el("i", "place busy"), "Worker slot running a check"));
}

// head says whose lane is below it. Its number and color are those in the list.
const named = c => c.width > 48;
function head(c) {
  const node = el("button", "lane", named(c) ? el("span", "detail", c.name) : null, sign(c.number ?? "+", c.color));
  node.type = "button";
  node.title = c.name;
  node.setAttribute("aria-label", `${c.name}, ${plural(c.of.length, "piece")} of work`);
  node.dataset.lane = c.key;
  node.dataset.key = `lane ${c.key || c.name}`;
  node.setAttribute("aria-pressed", String(c.key !== "" && view.open.has(c.key)));
  Object.assign(node.style, { left: `${c.left}px`, width: `${c.width}px` });
  return node;
}

// nameOf is a line for a lane that is too narrow for its name, such as on a phone.
function nameOf(c) {
  const node = line("button", { sign: sign(c.number ?? "+", c.color), title: c.name });
  node.type = "button";
  node.dataset.lane = c.key;
  node.dataset.key = `name ${c.key || c.name}`;
  node.setAttribute("aria-pressed", String(c.key !== "" && view.open.has(c.key)));
  return node;
}

function band(b) {
  const node = el("button", b.bad ? "band bad" : "band", title(b), b.note && !b.folded ? el("span", "detail", b.note) : null, ...b.places ?? []);
  if (b.batches) {
    node.classList.add("batches");
    b.batches.forEach(({ text, bad }, i) => {
      const label = el("span", bad ? "detail trouble" : "detail", text);
      label.style.top = `${b.centers[i]}px`;
      node.append(label);
    });
  }
  node.type = "button";
  node.dataset.key = node.dataset.show = b.key;
  if (b.pieces.length) node.setAttribute("aria-label", `${[...node.children].map(n => n.textContent).join(". ")}. Use left and right arrows to choose a branch.`);
  node.style.height = `${b.height}px`;
  // Beside a single row of dots, the words are level with it.
  if (b.height <= 56 && !b.batches) node.classList.add("low");
  node.setAttribute("aria-pressed", String(b.key === view.show && !matcher(view.find)));
  return node;
}

// Keep the stretches for links and search even when their counts all say zero.
// The worker squares still lead to the workers, and a phone has no overview of closed PRs.
function emptyQueue(upper, queue) {
  const label = queue.error ? "Queue unavailable" : queue.stopped ? "Queue stopped" : "Queue empty";
  const nodes = [el("p", "detail", label)];
  const places = upper.find(b => b.key === "checking")?.places;
  if (places?.length) {
    const workers = el("button", "band", ...places);
    workers.type = "button";
    workers.dataset.key = workers.dataset.show = "workers";
    nodes.push(workers);
  }
  if (matchMedia("(max-width: 899px)").matches && upper.some(b => b.hasClosed)) {
    const closed = el("button", "fold", "Closed pull requests");
    closed.type = "button";
    closed.dataset.key = closed.dataset.show = "drafts";
    nodes.push(closed);
  }
  return nodes;
}

// Worker squares need the DOM. Make them only when drawing the river.
function withWorkers(data, upper) {
  const machines = places(data, view.show);
  return upper.map(b => b.workers && machines ? { ...b, places: machines.nodes,
    least: 38 + machines.tall + (b.note ? 17 : 0) } : { ...b });
}

// A clock tick changes the durations and worker squares, but the dots
// and batch centers stay where the last layout put them.
export function refreshBands(bands, data, upper, plan) {
  const fresh = withWorkers(data, upper);
  if (!plan.bands.length) return put(bands, emptyQueue(fresh, data.queue));
  for (const b of plan.bands) {
    const next = fresh.find(n => n.key === b.key);
    if (next) Object.assign(b, { elapsed: next.elapsed, note: next.note, batches: next.batches, places: next.places });
  }
  put(bands, plan.bands.map(band));
}

// drawStream draws it all in the nodes that it is given, and returns where everything is.
// Chosen is what people look at, spotted the line that an event points to, and lit says which
// dots stand out, if not all do. Lanes split the river, and their names go in heads.
export function drawStream({ flow, dots, bands, log: lines, heads }, data, upper, log, { chosen, spotted, lit, lanes } = {}) {
  upper = withWorkers(data, upper);
  // The heading can wrap. Measure it in the same column before aligning
  // each batch label with the center of its own block of dots.
  const groups = upper.filter(b => b.batches);
  if (groups.length) {
    const probe = el("div", "band batches", ...groups.map(title));
    probe.style.visibility = "hidden";
    bands.append(probe);
    groups.forEach((b, i) => { b.heading = probe.children[i].offsetHeight; });
    probe.remove();
  }
  const empty = upper.length > 0 && upper.every(b => !b.pieces.length);
  // A selected grouping also shows landed commits. Leave a way to turn it off.
  if (heads) {
    const header = heads.parentNode;
    header.querySelector(".pick").hidden = !view.by && (empty || !upper.length);
    // Reserve the second row before measuring the top of the water.
    header.classList.toggle("grouped", Boolean(lanes?.length));
  }
  const place = () => layout(flow.clientWidth, empty ? [] : upper, { top: bands.offsetTop, lanes });
  let plan = place();
  if (heads) {
    const top = bands.offsetTop;
    put(heads, plan.columns.map(head));
    put(heads.previousElementSibling, plan.columns.filter(c => !named(c)).map(nameOf));
    if (bands.offsetTop !== top) plan = place();
  }
  bands.style.paddingBottom = `${plan.tail}px`;
  bands.classList.toggle("empty", empty);
  put(bands, empty ? emptyQueue(upper, data.queue) : plan.bands.map(band));
  plan.lanes = inOrder(lanesOf(data).filter(l => log.some(line => line.labels?.some(o => o.key === l.key))));
  // Labels get what the branch and production need on a phone, so that the titles keep the rest.
  plan.stageHeight = parseFloat(getComputedStyle(lines).getPropertyValue("--stage-height"));
  const room = Math.min(lines.clientWidth * .39, 200), wide = measureIn(lines, plan.stageHeight);
  log = log.map(line => line.labels ? { ...line, folded: view.open.has("labels") ? [] : foldLabels(line.labels, wide, room, chosen), all: view.open.has("labels") && foldLabels(line.labels, wide, room).length > 0 } : line);
  // What is at a commit already is above what is on its way there.
  for (const lane of plan.lanes) lane.down += rowsOf(log.find(line => line.labels?.some(o => o.key === lane.key)));
  lines.style.setProperty("--more", Math.max(0, plan.lanes.length - 1) + (log.some(l => l.side) ? 1 : 0));
  put(lines, log.map(line => logLine(line, chosen, line.key === spotted?.key, plan.lanes)));
  // The labels are left of the lines, so the longest says where those run.
  plan.gutter = Math.max(0, ...[...lines.querySelectorAll(".here, .tags .next")].map(b => b.offsetWidth - reach(plan.lanes[b.dataset.lane] ?? { out: 0 })));
  lines.style.setProperty("--gutter", `${plan.gutter}px`);
  // How high a line is depends on its text.
  plan.log = log.map((line, i) => ({ ...line, y: lines.offsetTop + lines.children[i].offsetTop, height: lines.children[i].offsetHeight }));
  drawFlow(dots, plan, lit, view.track, view.me);
  return plan;
}

// measureIn returns how wide a label with some words is in a place, without drawing it there.
let pen;
function measureIn(place, height) {
  const style = getComputedStyle(place), size = parseFloat(style.getPropertyValue("--label")) * parseFloat(getComputedStyle(document.documentElement).fontSize);
  pen ??= document.createElement("canvas").getContext("2d");
  pen.font = `700 ${size}px ${style.fontFamily}`;
  return words => Math.max(height, Math.min(128, pen.measureText(words).width + 8));
}

// tipOf says what a dot is.
export function tipOf(dot, plan) {
  const p = dot.piece, held = holder(p.group ?? [p]), band = plan.bands.find(b => b.key === dot.band);
  return [el("b", "", p.title), el("span", "", [`${p.author}, ${age(since(p.at))} ago`, p.mends, p.putFirst, p.madeWay, p.trouble, p.group || p.stack ? `stack of ${sizeOf(p.group ?? [p])}${held ? `, ${held.why}` : ""}` : "", checksText(p), p.lines ? `${plural(p.lines, "line")} changed` : "", band.name, band.note].filter(Boolean).join(" · "))];
}
