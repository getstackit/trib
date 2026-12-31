import { runsIn } from "../../hotfixes.js";
import { listMatches, matcher, overview } from "../../lists.js";
import { view } from "../../view.js";
import { listStretch } from "../../views/stretch.js";
import { placeHeading } from "../../words.js";
import { piecesOf, upperOf } from "../../work.js";
import { busy, repairs, states } from "../samples.js";
import { listed, looking, opened } from "./tools.js";

const stretch = (key, open, change, data = states.busy) => () => looking({ show: key, ...change }, () => {
  const d = data(), pieces = piecesOf(d);
  return listed(opened(open ? `[data-key="piece ${open}"]` : ".none", listStretch(d, upperOf(d, pieces, key).find(s => s.key === key), pieces, view.by)));
});

export default {
  name: "Work",
  about: "A line for each piece of work. A stack is one thing, with a bar for how far it has got and all its steps.",
  code: "views/stretch.js listStretch",
  examples: [
    ["In progress", stretch("drafts")],
    ["Queued, with a stack and work that was put first", stretch("line")],
    ["Handed back, one opened", stretch("back", "stock/api")],
    ["Reserved, expired and available repairs", stretch("back", "stock/api", {}, repairs)],
    ["To approve", stretch("review")],
    ["A hotfix goes first", stretch("line", "", {}, states.urgent)],
    ["A check failed", stretch("aside", "stock/api", {}, states.urgent)],
    ["No answer about it, opened", stretch("aside", "mail/queue", {}, states.unanswered)],
    ["Landing, opened", stretch("checking", "cart/total")],
    ["Landing together", stretch("checking", "", {}, states.landing)],
    ["Landing, slower than usual", stretch("checking", "", {}, states.landingSlow)],
    ["Landing, a check failed", stretch("checking", "", {}, states.landingFailed)],
    ["Landing by author", stretch("checking", "", { by: "author" }, states.landing)],
    [placeHeading("recovery"), stretch("recovery", "stock/api", {}, states.recovery)],
    [placeHeading("ahead"), stretch("ahead", "mail/queue", {}, states.batches)],
    ["By author", stretch("drafts", "", { by: "author" })],
    ["What a search finds", () => looking({ find: "search" }, () => { const d = busy(); return listed(listMatches(upperOf(d, piecesOf(d)), d.commits.map((c, i) => ({ ...c, where: runsIn(d, i) })), matcher("search"), "")); })],
    ["A search without matches", () => looking({ find: "x" }, () => listed(listMatches([], [], () => false, "")))],
    ["All work at a glance", () => looking({}, () => { const d = busy(), pieces = piecesOf(d); return listed(overview(upperOf(d, pieces), pieces)); })],
  ],
};
