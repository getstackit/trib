// Lay out the river in pixels. Measurements of the actual text come from stream.js.
const step = 18, gap = 8, folded = 30, stacked = 28, bend = 24;
export const trunk = 4, laneAt = 15, apart = 14;

// dotsOf returns the dots of a piece of work: one, or one for each pull request that lands
// with it. The last has the name of the work itself.
function dotsOf(piece) {
  const before = (piece.stack?.members ?? []).slice(0, -1).map(m => ({ piece, name: `${piece.name} ${m.branch}`, look: { ...piece, lines: 0, ring: null, trouble: "" } }));
  return [...before, { piece, name: piece.name, look: piece }].map((dot, i, all) => ({ ...dot, below: i ? all[i - 1].name : piece.below?.name }));
}

// rowsOf splits work into rows of dots. A stack that fits on one row isn't broken up.
function rowsOf(pieces, per) {
  const rows = [[]], block = pieces.flatMap(dotsOf);
  for (let i = 0; i < block.length;) {
    let end = i + 1;
    while (block[end] && (block[end].piece === block[i].piece || block[end].piece.group && block[end].piece.group === block[i].piece.group)) end++;
    const some = block.slice(i, end);
    i = end;
    if (some.length <= per && rows.at(-1).length + some.length > per) rows.push([]);
    for (const dot of some) {
      if (rows.at(-1).length === per) rows.push([]);
      rows.at(-1).push(dot);
    }
  }
  return rows.filter(r => r.length);
}

// tiesOf joins each dot to the one that it builds on, wherever that is.
function tiesOf(dots, batches) {
  const at = new Map(dots.map(d => [d.name, d]));
  return dots.flatMap(b => {
    const a = at.get(b.below);
    if (!a || a === b) return [];
    const beside = a.y === b.y && Math.abs(a.x - b.x) <= step, mid = (a.y + b.y) / 2;
    let d = a.y === b.y ? beside ? `M${a.x} ${a.y}H${b.x}` : `M${a.x} ${a.y}Q${(a.x + b.x) / 2} ${a.y - 15} ${b.x} ${b.y}` : `M${a.x} ${a.y}C${a.x} ${mid} ${b.x} ${mid} ${b.x} ${b.y}`;
    // A stack can skip entire batches. Route its line around those dots,
    // or an unrelated batch in the middle looks like part of the stack.
    // In a lane, only what is in that lane is in the way.
    const between = batches.filter(row => (row.lane == null || row.lane === a.lane && row.lane === b.lane) && row.y > Math.min(a.y, b.y) && row.y < Math.max(a.y, b.y));
    if (between.length) {
      const x = Math.min(Math.max(...between.map(row => row.right)) + gap, ...between.map(row => row.most ?? Infinity));
      const [top, bottom] = a.y < b.y ? [a, b] : [b, a];
      const enter = between[0].y - step / 2, leave = between.at(-1).y + step / 2;
      d = `M${top.x} ${top.y}C${top.x} ${enter} ${x} ${top.y} ${x} ${enter}V${leave}C${x} ${bottom.y} ${bottom.x} ${leave} ${bottom.x} ${bottom.y}`;
    }
    return [{ d, a: a.piece, b: b.piece, far: a.band !== b.band }];
  });
}

// Lanes end this far above where the river narrows. Trib checks and lands work of several groups
// together, so from there on it is in one place, and only its color says whose it is.
const mouth = 30, crowded = 12, together = ["aside", "ahead", "recovery", "checking"];

// columnsOf gives each lane its part of the river. One that a lot of work shares is wider.
function columnsOf(lanes, left, room) {
  const last = lanes.at(-1), each = room / (last.wide && last.of.length > crowded ? 8 : lanes.length);
  return lanes.map((l, i) => ({ ...l, left: left + i * each, width: l.wide ? room - i * each : each }));
}

// layout says how high each stretch is and where its dots go, in a river of this width that starts
// this far down. As far as lanes go, the river is as wide as it can be, and each dot is in its lane.
export function layout(width, bands, { top = 0, lanes = [] } = {}) {
  const label = width > 400 ? 156 : 134, room = width - label - 8, middle = label + room / 2, dots = [], batches = [];
  const columns = lanes.length ? columnsOf(lanes, label, room) : [], split = b => columns.length > 0 && !together.includes(b.key);
  const colors = new Map(lanes.flatMap(l => l.of.map(p => [p, l.color])));
  let y = top;
  const placed = bands.map((b, i) => {
    if (split(b)) return inLanes(b, bands[i + 1]);
    const left = b.side ? middle + 26 : label + 10, per = Math.max(1, Math.floor((b.side ? label + room - left - 2 : room - 20) / step));
    const blocks = b.blocks.map(block => rowsOf(block, per)), lines = blocks.reduce((n, rows) => n + rows.length, 0);
    // Leave room for the heading above a column of batch labels.
    const heading = b.heading ?? 0;
    const tall = Math.max(0, lines * step + (b.blocks.length - 1) * gap), height = b.folded ? folded : Math.max(b.least ?? 56, heading + tall + 26);
    let at = y + (height + heading - tall) / 2 + step / 2, widest = 0;
    const centers = [];
    for (const rows of blocks) {
      centers.push(at - y + (rows.length - 1) * step / 2);
      for (const line of rows) {
        const start = b.side ? left + step / 2 : middle - (line.length - 1) * step / 2;
        if (b.batches) batches.push({ y: at, right: start + (line.length - .5) * step });
        widest = Math.max(widest, line.length * step);
        line.forEach((dot, j) => dots.push({ ...dot, band: b.key, x: start + j * step, y: at, pool: b.bad ? "--bad-ground" : "--shoal" }));
        at += step;
      }
      at += gap;
    }
    const band = { ...b, y, height, left, tall, widest, centers, half: b.folded ? 6 : b.side ? 11 : Math.max(11, widest / 2 + 9) };
    y += height;
    return band;
  });
  for (const dot of dots) dot.color = colors.get(dot.piece);
  const last = placed.findLast(b => b.ends);
  // If nothing is below the lanes, the river goes on for a bit so that they can end.
  const tail = last && last === placed.at(-1) ? mouth : 0;
  return { bands: placed, columns, dots, ties: tiesOf(dots, batches), middle, height: y + tail, tail, ends: last?.ends };

  // inLanes places the dots of a stretch. Blocks stay apart from each other, across all lanes.
  function inLanes(b, next) {
    const heading = b.heading ?? 0;
    const blocks = b.blocks.map(block => columns.map(c => rowsOf(block.filter(p => c.of.includes(p)), Math.max(1, Math.floor((c.width - (c.wide ? 14 : 4)) / step))))), high = blocks.map(block => Math.max(1, ...block.map(rows => rows.length)));
    const tall = blocks.length ? high.reduce((n, h) => n + h, 0) * step + (blocks.length - 1) * gap : 0, height = b.folded ? folded : Math.max(b.least ?? 56, heading + tall + 26);
    let at = y + (height + heading - tall) / 2 + step / 2;
    const centers = [];
    blocks.forEach((block, n) => {
      centers.push(at - y + (high[n] - 1) * step / 2);
      block.forEach((rows, i) => rows.forEach((line, k) => {
        batches.push({ lane: i, y: at + k * step, right: columns[i].left + (columns[i].width + line.length * step) / 2, most: columns[i].left + columns[i].width - 3 });
        const start = columns[i].left + (columns[i].width - (line.length - 1) * step) / 2;
        line.forEach((dot, j) => dots.push({ ...dot, lane: i, band: b.key, x: start + j * step, y: at + k * step, pool: b.bad ? "--bad-ground" : "--shoal" }));
      }));
      at += high[n] * step + gap;
    });
    const band = { ...b, side: false, y, height: height + (next && !split(next) ? mouth : 0), tall, centers, half: room / 2, ends: y + height };
    y += band.height;
    return band;
  }
}

// banks draws the water, as wide as the dots on it.
export function banks({ bands, middle: x, height, ends }) {
  const inset = b => b.folded ? 4 : 8, edge = [...bands.map(b => [b.y + inset(b), b.ends && b.ends === ends ? ends : b.y + b.height - inset(b), b.half]), [height, height, trunk]];
  const bend = (from, to, y1, y2) => `C${from} ${(y1 + y2) / 2} ${to} ${(y1 + y2) / 2} ${to} ${y2}`;
  let right = "", left = "";
  edge.forEach(([top, bottom, half], i) => {
    const next = edge[i + 1], before = edge[i - 1];
    right += `V${bottom}` + (next ? bend(x + half, x + next[2], bottom, next[0]) : "");
    left = (i ? `V${top}` : `V${top + 10}`) + (before ? bend(x - half, x - before[2], top, before[1]) : "") + left;
  });
  const [top, , half] = edge[0], round = Math.min(10, half);
  return `M${x} ${top}H${x + half - round}q${round} 0 ${round} 10${right}H${x - trunk}${left}Q${x - half} ${top} ${x - half + round} ${top}Z`;
}

// inOrder says which line runs where, from the left. The higher up a stage leaves the branch,
// the closer to it its line runs, so none cross. Of two from the same commit, the longer one is closer. Lines that go to the same commit have their
// labels below each other.
export function inOrder(lanes) {
  const from = l => l.from ?? Infinity, sorted = lanes.toSorted((a, b) => from(b) - from(a) || b.to - a.to);
  return sorted.map((lane, out) => ({ ...lane, out, down: sorted.slice(out + 1).filter(l => l.to === lane.to).length }));
}

// reach says how far the label of a line can go to the right before the log needs a gutter.
export const reach = lane => laneAt + apart * lane.out - 9;

// branchOf says where the branch runs. The lines of stages that are under way are left of it,
// and there is always room for one, so that the page rarely moves.
export const branchOf = plan => plan.gutter + laneAt + 16 + apart * Math.max(0, plan.lanes.length - 1);

// pathOf says how the line of a stage that is under way runs, from where it leaves the branch to
// the commit that it is on its way to, and where its label is. If a line closer to the branch goes
// there too, this one runs into it above its own label. What failed didn't get there, so it stops
// at its label. At says how far down a commit is.
export const stops = lane => ["failed", "triage"].includes(lane.how);
export function pathOf(lane, lanes, x, branchAt, at) {
  const { from, to, out, down } = lane, failed = stops(lane), goal = at(to), label = goal + stacked * down;
  const start = from == null ? label + bend : at(from), up = Math.sign((failed ? label : goal) - start);
  const next = up < 0 && lanes.find(l => l.out > out && l.to === to && !stops(l) && (l.from == null || l.from > to));
  // Neighbors can be closer together than two whole bends.
  const turn = failed ? bend : Math.min(bend, Math.abs(goal - start) / 2);
  const leave = from == null ? `M${x} ${start}` : `M${branchAt} ${start}C${branchAt} ${start + turn * .55 * up} ${x} ${start + turn * .4 * up} ${x} ${start + turn * up}`;
  const join = (to, y, by) => `V${y - by * up}C${x} ${y - by * .4 * up} ${to} ${y - by * .55 * up} ${to} ${y}`;
  const end = failed ? `V${label}` : next ? join(x + apart * (next.out - out), Math.max(label - 16, goal + bend), apart) : join(branchAt, goal, turn);
  return { d: leave + end, label, up };
}
