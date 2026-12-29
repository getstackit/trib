import { states } from "../samples.js";
import { quiet, stream } from "./tools.js";

export default {
  name: "Rows of the river",
  about: "What is behind a row that somebody picks, points at or gets to with the keyboard. It is paler than the river, which runs through it, and never touches the next one. What is picked has a thin edge all around, and the keyboard’s ring takes its place.",
  code: ".band .commit",
  narrow: true,
  examples: [
    ["Picked, below one that is pointed at", stream(states.busy, { view: { show: "checking" }, rows: { hovered: "[data-show=line]" } })],
    ["The keyboard is there, below one that is pointed at", stream(states.busy, { view: { show: "checking" }, rows: { hovered: "[data-show=line]", focused: "[data-show=checking]" } })],
    ["The keyboard is above what is picked", stream(states.busy, { view: { show: "checking" }, rows: { focused: "[data-show=line]" } })],
    ["All at once, with short rows", stream(states.recovery, { view: { show: "checking" }, rows: { hovered: ".band, .commit" } })],
    ["A commit is picked, above one that is pointed at", stream(states.busy, { upper: false, view: { show: `commit ${quiet().commits[1].sha}` }, rows: { hovered: ".commit:nth-child(3)" } })],
    ["The keyboard is at a commit", stream(states.busy, { upper: false, view: { show: `commit ${quiet().commits[1].sha}` }, rows: { focused: ".commit:nth-child(2) .title" } })],
  ],
};
