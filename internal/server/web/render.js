// Paint each region from the same model. User actions and live updates
// decide which regions need drawing.
import * as away from "./away.js";
import * as events from "./events.js";
import * as groups from "./groups.js";
import { linkTo } from "./inbox.js";
import * as message from "./message.js";
import { offered, offeredShort, overviewOf, put, row } from "./parts.js";
import { drawRiver } from "./river.js";
import { rows } from "./rows.js";
import { below } from "./address.js";
import { sectionsFor } from "./sections.js";
import { drawStream } from "./stream.js";
import { view } from "./view.js";
import * as views from "./views.js";
import { el, personOf, short } from "./words.js";

const $ = id => document.getElementById(id);

// Keep a followed branch visible as it moves, even when another selection is open.
function tracking({ data, upper, view }) {
  if (!view.track) return [];
  const band = upper.find(b => b.pieces.some(p => p.name === view.track));
  const landed = data.queue?.landed?.find(l => l.branch === view.track);
  const note = band?.name ?? (landed ? `Landed · ${short(landed.commit)}` : "No recent activity");
  const link = el("button", "fold", `Following ${view.track} · ${note}`);
  link.type = "button";
  link.dataset.key = "following";
  if (band) {
    link.dataset.show = band.key;
    link.dataset.piece = view.track;
  } else if (landed) link.dataset.show = `commit ${landed.commit}`;
  else link.disabled = true;
  const stop = el("button", "fold", "Stop following");
  stop.type = "button";
  stop.dataset.key = "stop";
  stop.dataset.track = view.track;
  return [link, stop];
}

// drawNames lets people choose whose work stands out, from all who have some on the page.
function drawNames({ pieces, data, view }) {
  const names = [...new Set([...pieces, ...data.commits].map(personOf).filter(Boolean))].sort((a, b) => a.localeCompare(b));
  if (view.me && !names.includes(view.me)) names.unshift(view.me);
  const all = ["", ...names], select = $("me");
  if (document.activeElement !== select && all.join("\n") !== [...select.options].map(o => o.value).join("\n"))
    select.replaceChildren(...all.map(n => {
      const option = new Option(n ? `Highlight ${n}` : "Highlight my work", n);
      option.dataset.name = n || "Nobody";
      return option;
    }));
  select.value = view.me;
  select.title = select.selectedOptions[0]?.text ?? select.getAttribute("aria-label");
}

export const stackOf = piece => p => p === piece || piece.group != null && p.group === piece.group;

// spotOf says where in the river the event is that someone picked: on a line of the
// branch, or on a piece of work that hasn't landed.
export function spotOf({ data, view, log, pieces }, spotted) {
  const e = events.numbered(spotted) ?? (view.show.startsWith("run ") ? events.landedIn(view.show) : null);
  if (!e) return null;
  const lineOf = sha => {
    const i = sha ? data.commits.findIndex(c => c.sha === sha) : -1;
    return i < 0 ? null : log.find(l => i >= l.from && i <= l.to);
  };
  const line = lineOf(e.commit) ?? lineOf(events.landing(e)), piece = line ? null : pieces.find(p => p.name === e.branch);
  return { n: e.n, line, piece, found: Boolean(line || piece) };
}

export function overview(page) {
  const { data, upper, looked, measured, mobile } = page;
  put($("tracking"), tracking(page));
  drawNames(page);
  // A selected view leads its column. Keep incidents and unusual measures in sight.
  const focused = !mobile && !looked.quiet;
  const { releases } = page;
  put($("overview"), focused ? overviewOf(upper, releases) : []);
  $("dials").hidden = focused && looked.key !== "dial" && !measured.some(d => d.off);
  put($("offers"), focused || looked.key === "environments" ? [] : releases.map(mobile ? offeredShort : offered));
  $("find").placeholder = mobile ? "Find work and events" : "Find work and events  /";
  put($("away"), away.summary(data));
}

export function stream(page, spot) {
  const { data, upper, log, pieces, about, group, by, matches, view } = page;
  const selected = pieces.find(p => p.name === about.work);
  return drawStream({ flow: $("flow"), dots: $("dots"), bands: $("bands"), log: $("log"), heads: $("heads") }, data, upper, log, { chosen: matches ? null : view.show, spotted: spot?.line,
    lit: spot?.piece ? p => p === spot.piece : selected ? stackOf(selected) : group ? p => group.pieces.includes(p) : matches, lanes: groups.lanesOf(by, view.by) });
}

export function sections(page, narrow) {
  const sections = sectionsFor(page, page.view.show, narrow ? 3 : 4);
  put($("sections"), sections.primary);
  if (!sections.more.length) $("more-sections").hidePopover();
  put($("more-sections"), sections.more);
  put($("inbox"), linkTo(page.wanted));
  $("inbox").href = below("needs");
  $("inbox").setAttribute("aria-current", sections.name === "Inbox" ? "page" : "false");
  return sections.name;
}

export function content(page, section) {
  const { looked, mobile, matches } = page;
  const content = looked.draw(page, looked.name);
  // Keep the section heading in view, including its count. More specific titles belong below it.
  const first = content[0];
  const count = matches ? first.textContent : "";
  if ($("result-count").textContent !== count) $("result-count").textContent = count;
  const heading = mobile && !looked.quiet && !matches && first?.matches("h2") && first.firstChild?.textContent === section;
  $("sheet-title").textContent = heading ? first.textContent : section;
  if (heading) first.hidden = true;
  $("work").classList.toggle("picked", !looked.quiet);
  $("work").classList.toggle("finding", Boolean(matches));
  $("pane").hidden = Boolean(looked.quiet) && !content.length;
  $("close").hidden = Boolean(looked.quiet);
  $("close").lastChild.textContent = mobile || matches ? "Close" : "Back to River";
  return content;
}

export const pickedRow = drawn => drawn.findIndex(r => r.stages?.some(s => `stage ${s.name}` === view.show) || r.commits?.some(c => `commit ${c.sha}` === view.show));

export function historyRows({ data, looked }, draw) {
  const history = looked.key === views.history.key;
  $("river").hidden = !history;
  const drawn = history ? rows(data, view.unfold) : [];
  if (!history) return drawn;
  $("river").classList.toggle("beside", drawn.some(r => r.lane > 0 || r.shape === "quarantine"));
  const picked = drawn[pickedRow(drawn)]?.commits;
  message.follow(view.show.startsWith("commit ") ? view.show.slice(7) : picked?.length === 1 ? picked[0].sha : "", draw);
  put($("rows"), drawn.map(r => row(data, r)));
  drawRiver($("water"), $("rows"), drawn);
  return drawn;
}
