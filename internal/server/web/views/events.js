// What the page opens on: the events, with all work in short beside them.
import { listOf } from "../groups.js";
import { overview } from "../lists.js";

export default {
  key: "events",
  quiet: true,
  draw: page => page.sorted ? listOf(page.by, page.view.by, page.data)
    : page.mobile ? [] : overview(page.upper, page.pieces, new Set(page.wanted.map(n => n.piece))),
};
