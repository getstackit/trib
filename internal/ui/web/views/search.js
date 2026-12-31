// What somebody searches for, in all of the river's stretches, in closed pull requests and in what landed.
import { runsIn } from "../hotfixes.js";
import { listMatches } from "../lists.js";
import { closedOf } from "../work.js";

export default {
  key: "search",
  draw: ({ data, upper, pieces, matches, view }) => listMatches([...upper, { key: "closed", name: "Closed pull requests", pieces: closedOf(pieces) }],
    data.commits.map((c, i) => ({ ...c, where: runsIn(data, i) })), matches, view.by),
};
