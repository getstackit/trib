// Draws how far something has got: a line for each stage that is there, with what its checks said.
import { check, printedBy } from "../parts.js";
import { el, length, plural } from "../words.js";
import { commit } from "./commit.js";
import { icon, mark } from "./icon.js";

// Up to this many checks that passed are named. More of them are only counted until somebody asks.
const named = 3;

// sumOf says what the checks that passed took, and which commits have the evidence for those that
// didn't have to run. Whatever didn't pass is loud, because people should see it by itself.
export function sumOf(checks) {
  const passed = checks.filter(c => c.state === "passed"), ran = passed.filter(c => !c.evidence && !c.reused);
  // They run at once, so together they take as long as the slowest.
  const longest = Math.max(0, ...ran.map(c => c.seconds ?? 0)), took = longest ? `in ${length(longest)}` : "";
  const note = passed.length && !ran.length ? "none had to run" : ran.length < passed.length ? `${ran.length} ran ${took}`.trim() : took;
  return { loud: checks.filter(c => c.state !== "passed"), passed, ran, fold: passed.length > named, note,
    from: Object.entries(Object.groupBy(passed.filter(c => c.evidence), c => c.evidence)).map(([sha, some]) => ({ sha, names: some.map(c => c.name) })),
    before: passed.filter(c => c.reused && !c.evidence).map(c => c.name) };
}

const names = all => el("span", "each", ...all.flatMap((name, i) => [i ? " " : null, el("span", "", `${name}${i < all.length - 1 ? "," : ""}`)]));

// proofs lists what is behind a count of checks. Those with evidence in the same commit share a line.
const proofs = (sum, linkOf) => el("ul", "proofs", ...sum.ran.map(c => el("li", "", el("span", "", printedBy(c.name, c.tape)), el("span", "detail", c.seconds ? `ran in ${length(c.seconds)}` : "ran"))),
  sum.before.length ? el("li", "", names(sum.before), el("span", "detail", "had passed before")) : null,
  ...sum.from.map(f => el("li", "", names(f.names), el("span", "detail", "evidence in ", commit(f.sha, linkOf(f.sha))))));

// count is how many passed. Pressing it shows which, unless they are there anyway.
function count(sum, key, open, always) {
  const text = `${plural(sum.passed.length, sum.loud.length ? "other" : "check")}${sum.loud.length ? " passed" : ""}`;
  if (always) return el("span", "passed", mark("passed"), text, sum.note ? el("span", "detail", sum.note) : null);
  const b = el("button", "fold", text, icon(open ? "down" : "more"));
  b.type = "button";
  b.dataset.key = b.dataset.fold = key;
  b.setAttribute("aria-expanded", String(open));
  return el("span", "passed", mark("passed"), b, sum.note ? el("span", "detail", sum.note) : null);
}

// stagesOf takes for each stage its label, what it says, its checks, notes about it, and what can be
// pressed there. Of a whole one all checks show. LinkOf gives the address of a commit.
export const stagesOf = (stages, linkOf) => el("ul", "stages", ...stages.map(s => {
  const sum = sumOf(s.checks ?? []), open = s.whole || s.open;
  return el("li", s.bad ? "bad" : "", s.label,
    el("div", "", el("div", "says", el("span", "", s.text),
      sum.loud.length ? el("ul", "checks", ...sum.loud.map(c => check(c))) : null,
      sum.fold ? count(sum, s.key, open, s.whole) : sum.passed.length ? el("ul", "checks", ...sum.passed.map(c => check(c, c.evidence || c.seconds ? undefined : ""))) : null),
    sum.fold && open ? proofs(sum, linkOf) : null,
    ...s.notes.map(n => el("p", n.bad ? "why trouble" : "detail", n.text))),
    s.acts?.length ? el("div", "acts", ...s.acts) : null);
}));
