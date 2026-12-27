// Draws how long checks take, each as a bar with a mark at the time that it usually takes. What
// passed before and didn't run again is one line. It is given how long each took so far, and notes
// that go below a check.
import { printedBy } from "../parts.js";
import { el, length } from "../words.js";
import { mark } from "./icon.js";

const order = ["failed", "running", "waiting", "passed"];
// Whole seconds are enough beside a bar.
const brief = s => s < 1 ? "<1s" : s < 10 ? `${Math.floor(s)}s` : length(s);

export function gauges(checks) {
  const ran = checks.filter(c => !c.reused && !c.evidence).sort((a, b) => order.indexOf(a.state) - order.indexOf(b.state) || b.took - a.took);
  const kept = checks.filter(c => c.reused || c.evidence), most = Math.max(1, ...ran.flatMap(c => [c.took, c.typical_seconds ?? 0]));
  const share = s => `${Math.round(1000 * s / most) / 10}%`;
  return el("ul", "gauges", ...ran.map(c => {
    const bar = el("i", c.late ? "late" : c.state), usual = c.typical_seconds ? el("b", "") : null;
    bar.style.width = share(c.took);
    if (usual) usual.style.left = share(c.typical_seconds);
    return el("li", c.state, mark(c.state), el("span", "name", printedBy(c.name, c.tape)), el("span", "length", bar, usual),
      el("span", c.late ? "time late" : "time", c.said || (c.state === "waiting" ? "waiting" : brief(c.took))),
      ...(c.notes ?? []).map(n => el("p", "detail", n)));
  }), kept.length ? el("li", "passed kept", mark("passed"), el("span", "detail", kept.map(c => c.name).join(", ")), el("span", "time", "passed before")) : null);
}
