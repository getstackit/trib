// What the page opens on: what needs somebody, beside the river, and above it on a phone.
import { listOf } from "../groups.js";
import { needsYou } from "../needs.js";
import { nextOf } from "../next.js";
import { headline } from "../rows.js";

export default {
  key: "events",
  quiet: true,
  draw: page => {
    const grouped = page.sorted ? listOf(page.by, page.view.by, page.data) : [];
    if (grouped.length && !page.wanted.length) return grouped;
    // On a phone the river has to show below what the headline says.
    const { title, bad: said } = headline(page.data), off = page.data.dials?.some(d => d.off), most = page.mobile ? title || off ? 1 : 3 : grouped.length ? 3 : 12;
    return [...needsYou(page.wanted, { most, said }), ...grouped.length || page.mobile ? grouped : nextOf(page.data, page.pieces)];
  },
};
