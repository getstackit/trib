import { matcher } from "../../lists.js";
import { placeHeading } from "../../words.js";
import { states } from "../samples.js";
import { stream } from "./tools.js";

export default {
  name: "River",
  about: "All work on its way, over the branch and its stages.",
  code: "stream.js drawStream",
  narrow: true,
  examples: [
    ["Busy", stream(states.busy)],
    ["One batch ahead", stream(states.batches)],
    [placeHeading("recovery"), stream(states.recovery)],
    ["A hotfix goes first, and a check failed", stream(states.urgent)],
    ["Queue empty", stream(states.healthy)],
    ["Queue empty with workers", stream(states.emptyWithWorkers)],
    ["Queue empty with a closed pull request", stream(states.closedOnly)],
    ["One piece is queued", stream(states.one)],
    ["Nothing can land", stream(states.stopped)],
    ["One stretch is picked", stream(states.busy, { view: { show: "line" } })],
    ["What a search finds stands out", stream(states.busy, { lit: matcher("search") })],
    ["One person’s work stands out", stream(states.busy, { view: { me: "Ann Lindqvist" } })],
    ["A lane for each session", stream(states.fewSessions, { by: "session" })],
    ["100 sessions, of which 4 have a lane", stream(states.manySessions, { by: "session" })],
    ["Lanes with failed, prioritized and hotfix work", stream(states.busy, { by: "session" })],
    ["A lane for each person", stream(states.batches, { by: "author" })],
    ["A lane for each folder", stream(states.urgent, { by: "folder" })],
    ["Pointing at a dot", stream(states.busy, { tip: "search/box" })],
    ["Landing is paused", stream(states.paused)],
  ],
};
