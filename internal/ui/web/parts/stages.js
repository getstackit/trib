// Draws how far something has got: a line for each stage that is there, with what its checks said.
import { check, printedBy } from "./checks.js";
import { el, length, plural } from "../words.js";
import { commit } from "./commit.js";
import { icon, mark } from "./icon.js";

// sumOf says which checks had to run, and which commits have the evidence for those that didn't.
// Whatever didn't pass is loud, because people should see it by itself.
export function sumOf(checks) {
  const passed = checks.filter(c => c.state === "passed");
  return { loud: checks.filter(c => c.state !== "passed"), passed, ran: passed.filter(c => !c.evidence && !c.reused),
    from: Object.entries(Object.groupBy(passed.filter(c => c.evidence), c => c.evidence)).map(([sha, some]) => ({ sha, names: some.map(c => c.name) })),
    before: passed.filter(c => c.reused && !c.evidence).map(c => c.name) };
}

const names = all => el("span", "each", ...all.flatMap((name, i) => [i ? " " : null, el("span", "", `${name}${i < all.length - 1 ? "," : ""}`)]));

// proofs lists what is behind a count of checks. Those with evidence in the same commit share a line.
const proofs = (sum, linkOf) => el("ul", "proofs", ...sum.ran.map(c => el("li", "", el("span", "", printedBy(c.name, c.tape)), c.seconds ? el("span", "detail", `ran in ${length(c.seconds)}`) : null)),
  sum.before.length ? el("li", "", names(sum.before), el("span", "detail", "had passed before")) : null,
  ...sum.from.map(f => el("li", "", names(f.names), el("span", "detail", "evidence in ", commit(f.sha, linkOf(f.sha))))));

// count is how many passed. Pressing it shows which, unless they are there anyway.
function count(sum, { key, open, whole }) {
  const text = `${plural(sum.passed.length, sum.loud.length ? "other" : "check")}${sum.loud.length ? " passed" : ""}`;
  if (whole) return el("span", "detail", text);
  const b = el("button", "fold", text, icon(open ? "down" : "more"));
  b.type = "button";
  b.dataset.key = b.dataset.fold = key;
  b.setAttribute("aria-expanded", String(Boolean(open)));
  return b;
}

// proven says how many of them passed before, on the work itself, and have evidence of that.
export const proven = text => el("span", "proven detail", icon("evidence"), text);
const provenOf = sum => {
  const n = sum.from.reduce((n, f) => n + f.names.length, 0);
  return n ? proven(n < sum.passed.length ? `${n} with evidence` : "evidence") : null;
};

const marks = { passed: "passed", checking: "running", waiting: "waiting" };

// stagesOf takes for each stage its label, how it is, what it says and its checks. Notes are news about
// it, and proof is what is only said beside its checks. Of a whole one all checks show, and the
// output of those that failed. LinkOf gives
// the address of a commit.
export const stagesOf = (stages, linkOf) => el("ul", "stages", ...stages.map(s => {
  const sum = sumOf(s.checks ?? []), state = marks[s.state] ?? "failed";
  return el("li", s.bad ? "bad" : "", s.label,
    el("div", "", el("div", `says ${state}`, el("span", "", mark(state), s.text), sum.passed.length ? count(sum, s) : null, provenOf(sum)),
      sum.loud.length ? el("ul", "checks", ...sum.loud.map(c => check(c))) : null,
      ...s.notes.map(n => el("p", s.bad ? "why trouble" : "detail", n)),
      s.whole && s.output ? el("pre", "", s.output) : null,
      sum.passed.length && (s.whole || s.open) ? [proofs(sum, linkOf), s.proof ? el("p", "detail", s.proof) : null] : null));
}));
