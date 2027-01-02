// The work in one stretch of the river. The workers are where it is checked if nothing is.
import { act, review } from "../review.js";
import { landing } from "../landing.js";
import { grouped, heading, lines, more, none } from "../lists.js";
import { closedOf, runsOf } from "../work.js";
import { el, plural } from "../words.js";
import { view as viewWorkers } from "../workers.js";

export default {
  key: "stretch", act,
  draw(page, name) {
    const stretch = page.upper.find(s => s.key === name);
    return [...listStretch(page.data, stretch, page.pieces, page.view.by), ...stretch.workers && !stretch.pieces.length ? viewWorkers(page.data) : []];
  },
};

const closed = pieces => {
  const of = closedOf(pieces);
  return of.length ? [heading("Closed pull requests"), ...lines("closed", of)] : [];
};

export function listStretch(data, stretch, pieces, by) {
  const title = el("h2", "", stretch.name, el("span", "detail", stretch.key === "review" ? ` ${plural(stretch.pieces.length, "change")}` : ` ${plural(stretch.pieces.length, "piece")} of work`)), of = stretch.pieces;
  const left = stretch.key === "drafts" ? closed(pieces) : [];
  if (!of.length) return left.length ? left : [title, none("Nothing here right now.")];
  if (stretch.key === "checking") return landing(data, stretch, pieces, by);
  if (stretch.key === "review") {
    const forge = data.queue.forge;
    const warning = forge?.error ? el("p", "why", `can’t ask ${forge.from}: ${forge.error}`) : null;
    const draw = p => review(data, p);
    return [title, warning, ...by ? grouped(of, by, draw) : lines("review", of, undefined, draw)];
  }
  if (by) return [title, ...grouped(of, by)];
  if (stretch.batches) {
    const ahead = of[0].ahead;
    const why = ahead ? `Tested on top of ${plural(ahead, "change")} still waiting to land. If the result on the branch differs, these checks start over.`
      : "A batch failed. TRIB is checking smaller parts to find the cause. Each landing still needs all required checks.";
    return [title, el("p", "detail", why), ...stretch.blocks.flatMap((block, i) => [
      heading(ahead ? "Next batch" : `Part ${i + 1}`, stretch.batches[i].text), ...lines(`batch ${block[0].run}`, block)])];
  }
  if (stretch.key === "line") {
    const held = of.filter(p => p.state === "held");
    return [title, ...runsOf(data, pieces).runs.flatMap((r, i) => [
      heading(["Next run", "The run after that"][i] ?? `Run ${i + 1}`, [r.note, r.pieces.length > 1 ? `${r.pieces.length} together` : ""].filter(Boolean).join(", ")), ...lines(`run ${i}`, r.pieces)]),
    ...(held.length ? [heading("Held", "until something else happens"), ...lines("held", held)] : [])];
  }
  if (stretch.key === "drafts") {
    const asleep = of.filter(p => p.dormant), stacks = data.queue.stacks;
    const source = stacks && (stacks.error ? `can’t ask ${stacks.from} about stacks: ${stacks.error}` : `stacks from ${stacks.from}`);
    return [title, source ? el("p", "detail", source) : null, ...lines("drafts", of.filter(p => !p.dormant)),
      asleep.length ? more("dormant", `${asleep.length === 1 ? "1 branch" : `${asleep.length} branches`} with nothing new for over a day`, ...lines("asleep", asleep, asleep.length)) : null, ...left];
  }
  return [title, ...lines(stretch.key, of)];
}
