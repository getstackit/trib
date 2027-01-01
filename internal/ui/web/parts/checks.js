import { el, length, short, since } from "../words.js";
import { detail } from "../depot.js";
import { mark } from "./icon.js";

// check draws how one went. A note given for it is said instead, and nothing if that is empty.
export function check(c, said) {
  let note = c.state;
  if (typeof said === "string") note = said;
  else if (c.evidence) note = `skipped, evidence in ${short(c.evidence)}`;
  else if (c.state === "running") note = `running for ${length(since(c.started))}`;
  else if (c.seconds) note = `${c.state} in ${length(c.seconds)}`;
  if (c.depot?.length) note = [note, "Depot", ...c.depot.map(detail)].filter(Boolean).join(" · ");
  return el("li", c.state, mark(c.state), printedBy(c.name, c.tape), note ? el("span", "detail", note) : null);
}

// printedBy names a check. If trib watch has what it prints, picking the name shows that.
export function printedBy(name, tape) {
  if (!tape) return name;
  const b = el("button", "fold printed", name);
  b.type = "button";
  b.dataset.show = b.dataset.key = `output ${tape}`;
  b.title = `See what ${name} prints`;
  return b;
}

// checksOf draws checks beside each other, because most of them only passed.
export const checksOf = checks => checks?.length ? el("ul", "checks", ...checks.map(c => check(c))) : null;

export const checksText = p => p.ring ? `${p.ring.passed} of ${p.ring.of} checks passed` : "";
