import { groupsFor, listOf } from "../../groups.js";
import { piecesOf } from "../../work.js";
import { states } from "../samples.js";
import { listed, looking, opened } from "./tools.js";

const by = (what, open, data = states.busy) => () => looking({}, () => {
  const d = data(), nodes = listOf(groupsFor(d, piecesOf(d), what), what, d);
  return listed(open ? opened(open, nodes) : nodes);
});

export default {
  name: "Groups",
  about: "All work by person, agent session or folder. The number is that of its lane in the river, and the one that is open stands out there.",
  code: "groups.js listOf",
  examples: [
    ["By session", by("session")],
    ["A session opened", by("session", "[data-key^='session ']")],
    ["Nobody used an agent", by("session", "", states.stageFailed)],
    ["By person", by("author")],
    ["By folder", by("folder")],
    ["Nothing is on its way", by("folder", "", states.healthy)],
  ],
};
