import * as events from "../../events.js";
import { view } from "../../view.js";
import { events as happened, snapshot, states } from "../samples.js";
import { answers, opened, place } from "./tools.js";

// list asks for events as the page does, so it takes a moment until they are there.
const list = (answer, { state = snapshot, feed = "", find = "", open = "", spot, more = false, breaks = false, about = {} } = {}) => async () => {
  answers["events.json"] = { events: answer, more };
  view.find = find;
  view.feed = feed;
  events.look({ stage: "nothing" }, () => {});
  await new Promise(done => events.look(about, done));
  if (breaks) {
    delete answers["events.json"];
    await new Promise(done => events.older(done));
  }
  const made = place("div", "happened", ...opened(open || ".none", events.draw(state(), spot).filter(Boolean)));
  view.feed = "";
  return made;
};

export default {
  name: "Events",
  about: "What happened, newest first. A blue ring marks what is still going on. A red icon marks what failed.",
  code: "events.js draw",
  examples: [
    ["Single ones, one picked", list(happened.single, { spot: { n: happened.single[2].n, found: true } })],
    ["Deploying and checking", list(happened.ongoing, { state: states.together })],
    ["All events while checking", list(happened.ongoing, { state: states.together, feed: "all" })],
    ["Something with steps", list(happened.steps)],
    ["Its steps", list(happened.steps, { open: "details" })],
    ["Activity", list(happened.activity)],
    ["Landing steps", list(happened.activity, { open: "details" })],
    ["Problems", list(happened.activity, { feed: "problems" })],
    ["All events", list(happened.activity, { feed: "all" })],
    ["Run outcomes", list(happened.outcomes)],
    ["Landing runs", list(happened.runs, { state: states.landingAgain })],
    ["Each step of a run", list(happened.runs, { about: { run: "4" } })],
    ["There are older ones", list(happened.single.slice(0, 2), { more: true })],
    ["None yet", list([])],
    ["A search without matches", list([], { find: "x" })],
    ["More can’t be loaded", list(happened.single.slice(0, 2), { more: true, breaks: true })],
  ],
};
