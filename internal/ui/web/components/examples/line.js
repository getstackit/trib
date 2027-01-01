import { dot as sign, line } from "../../parts/line.js";
import { el } from "../../words.js";
import { button, listed } from "./tools.js";

const lined = what => () => listed([line("div", what)]);

export default {
  name: "Line",
  about: "One thing in a list. It takes one row where there is room, and two if somebody should read what it says.",
  code: "parts/line.js",
  examples: [
    ["Quiet", lined({ sign: sign("ready"), title: "Send mail from a queue, so that a slow provider can’t hold up an order", by: "kim · 2 commits", time: "6m" })],
    ["Loud", lined({ sign: sign("back trouble"), title: "Read stock from the warehouse API instead of the nightly import", by: "lee · test failed", time: "12m", loud: true })],
    ["With something to press", () => el("div", "attention", line("div", { sign: sign("review"), title: "Add a search box to the header of every page", heading: true, by: "ann · waiting 40m", end: button("go", "Review #32"), loud: true }))],
    ["Too long for its row", lined({ sign: sign("draft"), title: "Let people pay with their phone at checkout, in every country where we sell something", by: "kim · started · pay/wallet", time: "10:46 AM" })],
  ],
};
