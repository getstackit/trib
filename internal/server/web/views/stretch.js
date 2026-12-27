// The work in one stretch of the river. The workers are where it is checked if nothing is.
import { listStretch } from "../lists.js";
import { view } from "../view.js";
import { view as viewWorkers } from "../workers.js";

export default {
  key: "stretch",
  draw(page, name) {
    const stretch = page.upper.find(s => s.key === name);
    return [...listStretch(page.data, stretch, page.pieces, view.by), ...stretch.places && !stretch.pieces.length ? viewWorkers(page.data) : []];
  },
};
