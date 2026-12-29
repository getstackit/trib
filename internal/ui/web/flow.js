import { apart, banks, branchOf, laneAt, pathOf, stops, trunk } from "./geometry.js";
import { personOf } from "./words.js";

// Draws the river of all work: a dot for each piece, on water that is as wide as the work
// in it. It narrows into the branch, which runs down beside the lines of log.js.
//
// A dot is hollow until its work is handed over, and larger if it changes more. The ring
// around it fills up with the checks that passed. Red with a cross is work that failed or
// that conflicts, and nothing else is red. What people put first and
// hotfixes have colors of their own, and a hotfix that was put first has both.
// Dots are as close as rings allow.
const sizes = [3, 4.25, 5.5], ring = 2.25, thick = 1.5;
// Changes of up to this many lines are small, and up to that many middling.
const small = 50, middling = 400;
const mostFar = 8;
const inks = { draft: ["--hollow"], review: ["--ink", true], back: ["--ink", true], aside: ["--ink", true], held: ["--water"], ready: ["--water", true], checking: ["--water", true] };

const svgNode = (tag, attributes) => {
  const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [name, value] of Object.entries(attributes)) node.setAttribute(name, value);
  return node;
};

const drawn = new WeakMap(); // the dots of each river, by piece

const still = matchMedia("(prefers-reduced-motion: reduce)");

// drawFlow draws a layout. Dots move to where they are now, and those that are gone run
// into the branch. Lit says which ones stand out, if not all do, and track is the one that
// people follow. The work of me has a rim.
export function drawFlow(svg, plan, lit, track, me) {
  const { bands, dots, ties, middle, log } = plan, branchAt = branchOf(plan), sideAt = branchAt + 16, water = [], commits = log.filter(l => !l.nowhere && !l.side);
  const spot = l => l.y + (l.labels ? 22 : 13), head = spot(commits[0]);
  const flow = (d, stroke, width, more) => water.push(svgNode("path", { d, fill: "none", stroke, "stroke-width": width, ...more }));
  if (bands.length) {
    water.push(svgNode("path", { d: banks(plan), fill: "var(--shoal)" }));
    if (plan.columns.length) {
      const left = plan.columns[0].left, right = 2 * middle - left;
      for (const b of bands.filter(b => b.bad)) for (const c of plan.columns.filter((_, i) => dots.some(d => d.band === b.key && d.lane === i)))
        water.push(svgNode("rect", { x: c.left + 4, y: b.y + 6, width: c.width - 8, height: b.height - 12, rx: 8, fill: "var(--bad-ground)" }));
      for (const c of plan.columns.slice(1)) flow(`M${c.left} ${bands[0].y}V${plan.ends}`, "var(--ground)", 2);
      for (const b of bands.slice(1).filter(b => b.ends)) flow(`M${left} ${b.y}H${right}`, "var(--ground)", 2, { "stroke-dasharray": "2 4" });
    }
    // It is level above the first labels, not behind them.
    const y = plan.height - 1, end = spot(log[0]) - 12, half = (y + end) / 2;
    flow(`M${middle} ${y}C${middle} ${half + 4} ${branchAt} ${half - 8} ${branchAt} ${end}V${head}`, "var(--shoal)", 2 * trunk);
  }
  const colorOf = l => l.water === "bad" ? "var(--bad)" : l.level < 0 ? "var(--new)" : `var(--level-${l.level})`;
  commits.forEach((l, i) => {
    const y = spot(l), last = i === commits.length - 1, d = `M${branchAt} ${y}V${last ? y + 26 : spot(commits[i + 1])}`;
    // Below the last stage the branch goes on, but there is nothing to say about it.
    flow(d, colorOf(l), last ? 3 : 2 * trunk, last ? { "stroke-dasharray": "3 5" } : {});
  });
  // A hotfix leaves the branch where the environment was, and comes back to it if it can.
  for (const line of new Set(log.filter(l => l.fix).map(l => l.line))) {
    const on = log.filter(l => l.line === line), at = i => spot(commits.find(l => i >= l.from && i <= l.to)), landed = on.filter(l => !l.fix.pending);
    const up = (from, to, more) => flow(`M${sideAt} ${from}V${to + 26}C${sideAt} ${to + 10} ${branchAt} ${to + 18} ${branchAt} ${to}`, "var(--hotfix)", 3, more);
    const top = spot(landed[0] ?? on[0]), dotted = { "stroke-dasharray": "1.5 5", "stroke-linecap": "round" };
    flow(`M${branchAt} ${at(line.base)}C${branchAt} ${at(line.base) - 16} ${sideAt} ${at(line.base) - 12} ${sideAt} ${at(line.base) - 28}V${top}`, "var(--hotfix)", 3, landed.length ? {} : dotted);
    if (landed.length && landed[0] !== on[0]) flow(`M${sideAt} ${top}V${spot(on[0])}`, "var(--hotfix)", 3, dotted);
    if (line.to != null) up(top, at(line.to), {});
    else if (line.coming && line.base) up(top, head, dotted);
    for (const l of on) water.push(svgNode("circle", { cx: sideAt, cy: spot(l), r: l.fix.runs ? 7 : 5, fill: "var(--ground)", stroke: l.fix.bad ? "var(--bad)" : "var(--hotfix)", "stroke-width": l.fix.runs ? 3 : 2.5 }));
  }
  for (const l of log.filter(l => l.side && !l.fix)) {
    flow(`M${branchAt} ${head}C${branchAt} ${spot(l) - 8} ${sideAt} ${head + 12} ${sideAt} ${spot(l)}`, "var(--bad)", 3);
    water.push(svgNode("circle", { cx: sideAt, cy: spot(l), r: 5, fill: "var(--ground)", stroke: "var(--bad)", "stroke-width": 2.5 }));
  }
  for (const lane of plan.lanes) water.push(...laneNodes(lane, plan.lanes, plan.gutter + laneAt + apart * lane.out, branchAt, commits, spot, plan.stageHeight));
  for (const l of commits) {
    if (l.more) flow(`M${branchAt} ${spot(l) - 7}v14`, "var(--ground)", 3, { "stroke-dasharray": "3 2.5" });
    else water.push(svgNode("circle", { cx: branchAt, cy: spot(l), r: l.labels ? 7 : 4.5, fill: "var(--ground)", stroke: l.fixes?.length ? "var(--hotfix)" : colorOf(l), "stroke-width": l.labels ? 3 : 2 }));
  }
  for (const b of bands.filter(b => b.side && b.widest)) {
    const fill = b.bad ? "var(--bad-ground)" : "var(--shoal)", y = b.y + b.height / 2, tall = b.tall + 12;
    water.push(svgNode("path", { d: `M${middle} ${y}H${b.left + 6}`, stroke: fill, "stroke-width": 9 }),
      svgNode("rect", { x: b.left - 3, y: y - tall / 2, width: b.widest + 6, height: tall, rx: 10, fill }));
  }

  let [wet, joints, top] = svg.children;
  if (!wet) svg.append(wet = svgNode("g", {}), joints = svgNode("g", {}), top = svgNode("g", {}));
  // Only touch the water if it changed, or what moves would start over.
  if (water.length !== wet.childNodes.length || water.some((n, i) => !n.isEqualNode(wet.childNodes[i]))) wet.replaceChildren(...water);

  // With many stacks across the river, only the one that people look at is joined all the way.
  const many = ties.filter(t => t.far).length > mostFar;
  joints.replaceChildren(...ties.map(t => {
    return t.node = svgNode("path", { class: `tie${t.far ? many ? " far many" : " far" : ""}`, d: t.d });
  }));

  const known = drawn.get(svg) ?? new Map(), first = !drawn.has(svg), gone = new Map(known);
  drawn.set(svg, known);
  for (const point of dots) {
    const { piece, name, look, x, y, pool, color } = point;
    let mark = known.get(name);
    gone.delete(name);
    if (!mark) {
      known.set(name, mark = markNode());
      top.append(mark);
      if (!first) { // it comes in from upstream
        mark.style.transform = `translate(${x}px, -12px)`;
        mark.getBoundingClientRect();
      }
    }
    point.node = mark;
    drawMark(mark, look, color);
    mark.style.transform = `translate(${x}px, ${y}px)`;
    mark.style.setProperty("--pool", `var(${pool})`);
    mark.classList.toggle("tracked", name === track);
    mark.classList.toggle("mine", Boolean(me) && personOf(piece) === me);
  }
  highlight(plan, lit, track);
  for (const [name, mark] of gone) {
    known.delete(name);
    mark.style.transform = `translate(${branchAt}px, ${head}px)`;
    setTimeout(() => mark.remove(), 900);
  }
}

// Refining a search changes which dots and ties stand out, without
// moving any of them or restarting their animations.
export function highlight(plan, lit, track) {
  for (const { a, b, node } of plan.ties) {
    const on = lit != null && lit(a) && lit(b);
    node.classList.toggle("on", on);
    node.classList.toggle("dim", lit != null && !on);
  }
  for (const { piece, node } of plan.dots) {
    node.classList.toggle("dim", piece.name !== track && lit != null && !lit(piece));
  }
}

// laneNodes draws that line. Only what is running now is hatched, and the hatching moves the way
// that the stage does.
function laneNodes(lane, lanes, x, branchAt, commits, spot, stageHeight) {
  const { how, to } = lane, failed = stops(lane), color = failed ? "var(--bad)" : "var(--water)";
  const { d, label, up } = pathOf(lane, lanes, x, branchAt, i => spot(commits.find(l => i >= l.from && i <= l.to)), stageHeight);
  const line = (stroke, width, more) => svgNode("path", { d, fill: "none", stroke, "stroke-width": width, ...more });
  const nodes = [];
  if (how === "moving" || how === "triage") {
    const id = `hatch-${lane.key.replace(/\W/g, "-")}`, hatch = svgNode("pattern", { id, width: 6, height: 6, patternUnits: "userSpaceOnUse", patternTransform: "rotate(45)" });
    hatch.append(svgNode("rect", { width: 6, height: 6, fill: "var(--ground)" }), svgNode("rect", { width: 6, height: 3, fill: color }));
    if (!still.matches) hatch.append(svgNode("animateTransform", { attributeName: "patternTransform", type: "translate", additive: "sum", from: "0 0", to: `0 ${6 * up}`, dur: "1.2s", repeatCount: "indefinite" }));
    nodes.push(hatch, line(color, 2 * trunk + 1), line(`url(#${id})`, 2 * trunk - 1));
  } else nodes.push(line(color, 2.5, failed ? {} : { "stroke-dasharray": "1.5 5", "stroke-linecap": "round" }));
  // The commits that trib looks through are on the line: a red ring can be to blame, gray is ruled out, and blue is being tested.
  for (const l of commits) if (lane.triage?.all.includes(l.from) && l.suspect && l.from !== to) nodes.push(svgNode("circle", { cx: x, cy: spot(l), class: l.suspect,
    ...{ trying: { r: 6, fill: "var(--water)", stroke: "var(--ground)" }, maybe: { r: 5, fill: "var(--ground)", stroke: "var(--bad)" }, cleared: { r: 4.5, fill: "var(--done)", stroke: "var(--ground)" } }[l.suspect], "stroke-width": 2 }));
  if (failed) nodes.push(svgNode("circle", { cx: x, cy: label, r: 5.5, fill: color, stroke: color, "stroke-width": 2.5 }),
    svgNode("path", { d: `M${x - 2.5} ${label - 2.5}l5 5m0 -5l-5 5`, stroke: "light-dark(#fff, #191919)", "stroke-width": 1.75, "stroke-linecap": "round" }));
  return nodes;
}

function markNode() {
  const g = svgNode("g", { class: "pip" });
  g.append(svgNode("circle", { class: "track" }), svgNode("circle", { class: "core" }), svgNode("circle", { class: "ring", pathLength: 1 }), svgNode("path", { class: "cross" }));
  return g;
}

// drawMark draws a dot. The color is that of its lane. What failed, a hotfix and what people put
// first keep their own, and the ring is blue for all that is on its way.
function drawMark(mark, piece, color) {
  const [track, core, done, cross] = mark.children, own = color && !piece.trouble && !piece.mends && !piece.first, [ink, full] = piece.trouble ? ["--bad", true] : piece.mends ? ["--hotfix", inks[piece.state][1]] : piece.first ? ["--first", inks[piece.state][1]]  : own ? [`--lane-${color}`, inks[piece.state][1]] : inks[piece.state];
  const lines = piece.lines ?? 0, size = sizes[lines <= small ? 0 : lines <= middling ? 1 : 2], r = piece.trouble ? Math.max(size, sizes[1]) : size;
  const set = (node, attributes) => {
    for (const [name, value] of Object.entries(attributes)) if (node.getAttribute(name) !== String(value)) node.setAttribute(name, value);
  };
  mark.classList.toggle("both", Boolean(piece.mends && piece.first && !piece.trouble));
  mark.style.color = `var(${ink})`;
  mark.style.setProperty("--turn", own ? "var(--water)" : "currentColor");
  set(core, { r: full ? r : r - .75, fill: full ? "currentColor" : "var(--ground)", stroke: full ? "none" : "currentColor", "stroke-dasharray": piece.dormant ? "1.5 2" : "none" });
  const around = { r: r + ring, "stroke-width": thick, visibility: piece.ring ? "visible" : "hidden" }, share = piece.ring ? piece.ring.passed / piece.ring.of : 0;
  set(track, around);
  // A dash of no length would still be a point.
  set(done, { ...around, "stroke-dasharray": `${share} 2`, visibility: share ? "visible" : "hidden" });
  const c = r * .45;
  set(cross, { d: `M${-c} ${-c}L${c} ${c}M${c} ${-c}L${-c} ${c}`, visibility: piece.trouble ? "visible" : "hidden" });
}

// dot draws a piece of work by itself.
export function dot(piece) {
  const mark = markNode();
  drawMark(mark, piece);
  mark.style.setProperty("--pool", "var(--ground)");
  return mark;
}
