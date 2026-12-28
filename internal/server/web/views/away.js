// All that somebody missed. A link from somebody else has nothing to show, because each
// browser only knows when its own user was away.
import { view } from "../away.js";

export default { key: "away", instead: "events", here: page => page.away, draw: page => view(page.data) };
