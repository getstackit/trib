// What somebody searches for, in all of the river's stretches and in closed pull requests.
import { listMatches } from "../lists.js";
import { closedOf } from "../work.js";

export default {
  key: "search",
  draw: page => listMatches([...page.upper, { key: "closed", name: "Closed pull requests", pieces: closedOf(page.pieces) }], page.matches, page.view.by),
};
