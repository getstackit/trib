// What the page opens on: what needs somebody, beside the river, and above it on a phone.
import { listOf } from "../groups.js";
import { needsYou } from "../needs.js";
import { headline } from "../rows.js";

export default {
  key: "events",
  quiet: true,
  draw: page => {
    const grouped = page.sorted ? listOf(page.by, page.view.by, page.data) : [];
    if (grouped.length && !page.wanted.length) return grouped;
    // On a phone the river has to show below what is broken.
    const said = headline(page.data).bad, most = page.mobile ? said ? 1 : 3 : grouped.length ? 3 : 12;
    return [...needsYou(page.wanted, { most, said }), ...grouped];
  },
};
