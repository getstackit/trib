// One landing run: what became of it, how its checks went and why any started again. What lands now
// is one too, so that is drawn the same.
import { landingOf } from "../landing.js";

export default { key: "run", named: true, about: run => ({ run }), draw: (page, id) => landingOf(id, page.data, page.upper.find(s => s.key === "checking"), page.pieces) };
