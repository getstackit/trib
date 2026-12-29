import * as away from "../../away.js";
import { el } from "../../words.js";
import { ago, missed, states } from "../samples.js";
import { listed, looking, opened, place, state } from "./tools.js";

const absent = (data, was = missed) => () => looking({}, () => { const d = data(), a = was(); return place("section", "away", ...away.draw(a.from, away.factsOf(a, d))); });

export default {
  name: "While you were away",
  about: "For somebody who didn’t look for half an hour: what landed, and what went wrong and was fixed. What needs them is right below. It goes once they have seen it.",
  code: "away.js, parts/away.css",
  examples: [
    ["Something went wrong", absent(states.busy)],
    ["During a slowdown", () => el("div", "", state(states.slow)(), absent(states.slow)())],
    ["All went well", absent(states.nothingReady, () => missed(true))],
    ["All that happened", () => listed(away.listOf(missed(), states.busy()))],
    ["A session opened", () => looking({}, () => listed(opened("[data-key]:not([data-key='away rest'])", away.listOf(missed(true), states.busy()))))],
    ["They were away for longer than trib knows", () => listed(away.listOf({ ...missed(true), landed: [] }, states.busy(), ago(9e5)))],
  ],
};
