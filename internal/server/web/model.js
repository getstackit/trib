// Work out what belongs on the page without touching its DOM, its address
// or the previous selection. Time-dependent labels are refreshed by the clock.
import { groupsFor, openedOf } from "./groups.js";
import { strandedFixes } from "./hotfixes.js";
import { matcher } from "./lists.js";
import { logOf, shows } from "./log.js";
import { offers } from "./offers.js";
import { follow } from "./view.js";
import * as views from "./views.js";
import { needs, piecesOf, upperOf } from "./work.js";

// pickedOf returns what the events are about, if that isn't everything.
function pickedOf(view, matches, pieces) {
  const piece = [...view.open].findLast(key => key.startsWith("piece "));
  if (piece) return { work: piece.slice(6) };
  if (matches) return {};
  if (view.show !== "checking") return views.aboutOf(view.show, view);
  const { run } = pieces.find(p => p.state === "checking" && !p.among && !p.ahead) ?? {};
  return run ? { run } : {};
}

export function model(data, selection, measured, mobile, away) {
  const pieces = piecesOf(data), upper = upperOf(data, pieces, selection.show);
  const view = { ...selection, show: follow(selection, upper, data.commits) };
  view.show = views.settle(view.show, { data, measured, mobile, away, view });
  const by = view.by ? groupsFor(data, pieces, view.by) : [];
  const sorted = Boolean(view.by) && !view.find.trim() && view.show === (mobile ? "groups" : "events");
  const group = sorted ? openedOf(by, view.open) : null;
  const log = logOf(data, view.me, group?.commits);
  if (!views.known(view.show, upper) && !shows(log, view.show)
      && !data.commits.some(c => view.show === `commit ${c.sha}`)
      && !data.stages.some(s => view.show === `stage ${s.name}`)) view.show = "main";

  const stranded = strandedFixes(data), branches = new Set(stranded.map(f => f.branch));
  const wanted = [...stranded, ...needs(data, pieces.filter(p => !branches.has(p.name)))];
  const matches = upper.length ? matcher(view.find) : null;
  const looked = views.lookedAt(view.show, upper, Boolean(matches));
  return { data, view, measured, mobile, pieces, upper, by, sorted, group, log, wanted,
    matches, looked, about: pickedOf(view, matches, pieces), releases: offers(data) };
}
