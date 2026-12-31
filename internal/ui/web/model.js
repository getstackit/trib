// @ts-check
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

// The subset of a complete status used for selection. A loading or error
// response without stages is handled before a model is made.
/**
 * @typedef {{name: string, after?: string, state: string, behind: number, checks: object[], environment?: object}} Stage
 * @typedef {{repo: string, branch: string, commits: {sha: string, title: string}[], stages: Stage[], queue?: object, test_book?: string}} Status
 * @typedef {{name: string, title: string, state: string, run?: string, among?: number, ahead?: number}} Piece
 * @typedef {{show: string, track: string, stage: string, commit: string, find: string, feed: string, by: string, me: string, code: string, open: Set<string>, unfold: Set<string>}} View
 * @typedef {{work?: string, stage?: string, run?: string, commit?: string}} Subject
 * @typedef {{key: string, off?: boolean}} Dial
 * @typedef {{data: Status, view: View, measured: Dial[], mobile: boolean, pieces: Piece[],
 *   upper: ReturnType<typeof upperOf>, by: ReturnType<typeof groupsFor>, sorted: boolean,
 *   group: ReturnType<typeof openedOf> | null, log: ReturnType<typeof logOf>,
 *   wanted: object[], matches: ((p: Piece) => boolean) | null,
 *   looked: import("./views.js").DashboardView & {name: string}, about: Subject,
 *   releases: ReturnType<typeof offers>}} PageModel
 */

// pickedOf returns what the events are about, if that isn't everything.
/** @param {View} view @param {((p: Piece) => boolean) | null} matches @param {Piece[]} pieces @returns {Subject} */
function pickedOf(view, matches, pieces) {
  const piece = [...view.open].findLast(key => key.startsWith("piece "));
  if (piece) return { work: piece.slice(6) };
  if (matches) return {};
  if (view.show !== "checking") return views.aboutOf(view.show, view);
  const { run } = pieces.find(p => p.state === "checking" && !p.among && !p.ahead) ?? {};
  return run ? { run } : {};
}

/**
 * @param {Status} data
 * @param {View} selection
 * @param {Dial[]} measured
 * @param {boolean} mobile
 * @param {boolean} away
 * @returns {PageModel}
 */
export function model(data, selection, measured, mobile, away) {
  /** @type {Piece[]} */
  const pieces = piecesOf(data);
  const upper = upperOf(data, pieces, selection.show);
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
