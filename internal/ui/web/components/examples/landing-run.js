import * as events from "../../events.js";
import { landingOf } from "../../landing.js";
import { view } from "../../view.js";
import { piecesOf, upperOf } from "../../work.js";
import { ago, events as happened, states } from "../samples.js";
import { answers, listed, looking, quiet } from "./tools.js";

// ran is a landing run, or what lands now, with its events.
const ran = (id, data = quiet, answer = happened.runs) => async () => {
  answers["events.json"] = { events: answer, more: false };
  view.find = "";
  events.look({ stage: "nothing" }, () => {});
  await new Promise(done => events.look({ run: id }, done));
  return looking({ show: `run ${id}` }, () => { const d = data(), pieces = piecesOf(d); return listed(landingOf(id, d, upperOf(d, pieces, "checking").find(s => s.key === "checking"), pieces).flat()); });
};

const cameBack = [
  ...[["cart/total", "Round totals in the cart", "sam"], ["cart/rows", "Draw the basket as a table", "lee"]].map(([branch, title, by]) => ({ kind: "work-checking", text: `checking: ${title}`, branch, title, by, among: 2 })),
  { kind: "work-returned", text: "handed back: Draw the basket as a table", branch: "cart/rows", title: "Draw the basket as a table", by: "lee", why: "conflicts with main in checkout/basket.go" },
  { kind: "work-landed", text: "landed: Round totals in the cart", branch: "cart/total", title: "Round totals in the cart", by: "sam", commit: "0001".repeat(10) },
].map((e, i) => ({ n: i + 1, time: ago(300 - i * 60), run: "8", of: ["run 8"], ...e })).reverse();

export default {
  name: "Landing run",
  about: "One go at landing some work: what became of it, how its checks went, and why any started again. What lands now is drawn the same.",
  code: "landing.js landingOf",
  examples: [
    ["It landed, though a check started again", ran("4")],
    ["What lands now, where a check started again", ran("5", states.landingAgain)],
    ["It landed what another run had checked", ran("7")],
    ["It failed", ran("1")],
    ["One of two came back", ran("8", quiet, cameBack)],
    ["It landed after that", ran("2")],
    ["Beside what lands now", ran("3")],
    ["It was too long ago", ran("0", quiet, [])],
  ],
};
