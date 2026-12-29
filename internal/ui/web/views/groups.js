// All work by who does it, which is a list of its own on a phone only. Elsewhere it is beside
// the events, see events.js.
import { listOf } from "../groups.js";

export default {
  key: "groups",
  instead: "events",
  here: page => page.mobile && Boolean(page.view.by),
  draw: page => page.sorted ? listOf(page.by, page.view.by, page.data) : [],
};
