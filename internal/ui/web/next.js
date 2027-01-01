// What lands next, in order, where there is room beside the river. Its dots don't say what they are.
import { work } from "./lists.js";
import { runsOf, stretches } from "./work.js";
import { el, placeName } from "./words.js";

const shown = 8;

// soon is when something lands, if that is known.
const soon = note => note.startsWith("lands in about") ? note.replace("lands in about", "in") : "";

export function nextOf(data, pieces) {
  const now = stretches(data, pieces).filter(s => s.batches || s.key === "checking").reverse();
  const moving = [...now.flatMap(s => s.blocks.flatMap(block => block.map(p => [p, soon(s.note ?? "") || "now"]))),
    ...runsOf(data, pieces).runs.flatMap(r => r.pieces.map(p => [p, soon(r.note)]))];
  if (!moving.length) return [];
  const rows = moving.slice(0, shown).map(([p, end]) => work(p, { end: el("span", "time", end), bare: true }));
  const all = el("button", "fold", `All ${placeName("line")}`);
  all.type = "button";
  all.dataset.show = all.dataset.key = "line";
  return [el("h2", "", "Landing next", el("span", "number", ` ${moving.length}`)), ...rows, moving.length > shown ? all : null].filter(Boolean);
}
