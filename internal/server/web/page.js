// Draws status.json. Everything in it came from someone's commit, so it only
// ever goes on the page as text.
import * as events from "./events.js";
import { matcher } from "./lists.js";
import { below, root } from "./address.js";
import { act, offers, open as openPromotion, shownCommit } from "./promote.js";
import { strandedFixes } from "./hotfixes.js";
import { logOf, shows } from "./log.js";
import { showAccount } from "./parts/account.js";
import { below as placeMenu, closeOnMove, dropdowns } from "./parts/pop.js";
import * as away from "./away.js";
import * as code from "./code.js";
import { dialOf } from "./behind.js";
import * as releases from "./releases.js";
import * as groups from "./groups.js";
import { dialsOf } from "./dials.js";
import { dials as drawDials, explain, phoneDials } from "./parts/dials.js";
import { headline as drawHeadline } from "./parts/headline.js";
import * as message from "./message.js";
import * as panel from "./panel.js";
import { offered, offeredShort, overviewOf, put, row, times } from "./parts.js";
import { drawStream, tipOf, upperOf } from "./stream.js";
import * as inbox from "./inbox.js";
import { explain as explainPlace, workerOf } from "./workers.js";
import { colorLevels, drawRiver } from "./river.js";
import { headline, rows, troubled } from "./rows.js";
import * as navigation from "./view.js";
import { sectionsFor } from "./sections.js";
import * as views from "./views.js";
import { needs, piecesOf } from "./work.js";
import { age, el, personOf, short, since } from "./words.js";

const { view } = navigation;
const $ = id => document.getElementById(id);
let data, reached = 0, drawn = [], plan, arrived = false;
let spotted = 0; // the number of the event that someone picked

// pickedOf returns what the events are about, if that isn't everything.
function pickedOf(matches, pieces) {
  const piece = [...view.open].findLast(key => key.startsWith("piece "));
  if (piece) return { work: piece.slice(6) };
  if (matches) return {};
  if (view.show !== "checking") return views.aboutOf(view.show);
  const { run } = pieces.find(p => p.state === "checking" && !p.among && !p.ahead) ?? {};
  return run ? { run } : {};
}

// spotOf says where in the river the event is that someone picked: on a line of the
// branch, or on a piece of work that hasn't landed.
function spotOf(log, pieces) {
  const e = events.numbered(spotted) ?? (view.show.startsWith("run ") ? events.landedIn(view.show) : null);
  if (!e) return null;
  const lineOf = sha => {
    const i = sha ? data.commits.findIndex(c => c.sha === sha) : -1;
    return i < 0 ? null : log.find(l => i >= l.from && i <= l.to);
  };
  const line = lineOf(e.commit) ?? lineOf(events.landing(e)), piece = line ? null : pieces.find(p => p.name === e.branch);
  return { n: e.n, line, piece, found: Boolean(line || piece) };
}

let asked = []; // what needs people
let expandedDials = false;
const mobile = matchMedia("(max-width: 899px)");
let opener, modal = null, cursor = "";

// Only the top sheet takes input. Keep the dropdown popover available above it.
function sheet(next) {
  if (next === modal) return;
  const pane = $("pane"), events = $("events");
  if (modal) {
    modal.removeAttribute("role");
    modal.removeAttribute("aria-modal");
    if (modal === pane) pane.removeAttribute("aria-labelledby");
  }
  if ((next === pane) !== pane.classList.contains("sheet")) {
    pane.classList.toggle("sheet", next === pane);
    (next === pane ? pane : $("work")).append(events);
  }
  for (const n of document.querySelectorAll("body > [role=status], header, main > :not(#work), #work > *")) n.inert = Boolean(next && n !== next);
  modal = next;
  if (modal) {
    opener = modal === events ? $("panel") : document.activeElement;
    if (modal === pane) pane.setAttribute("aria-labelledby", "sheet-title");
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");
    $(modal === events ? "raise" : "close").focus({ preventScroll: true });
  } else {
    // What led here may have been drawn again since.
    const again = opener?.isConnected ? opener : [...document.querySelectorAll("[data-key]")].find(n => n.dataset.key === opener?.dataset.key);
    again?.focus({ preventScroll: true });
  }
}

// Keep a followed branch visible as it moves, even when another selection is open.
function tracking(upper) {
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
function drawNames(pieces) {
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
}

const stackOf = piece => p => p === piece || piece.group != null && p.group === piece.group;

// drawWork draws the river of all work and the list beside it.
function drawWork(bad, measured) {
  const at = cursor; // drawing the stretches again takes the focus from them for a moment
  const pieces = piecesOf(data);
  const upper = upperOf(data, pieces, view.show);
  // What people look at stays, whatever happens in it.
  // On a phone that would cover the headline.
  if (!view.show) navigation.start(bad && !mobile.matches ? "main" : "events");
  navigation.follow(upper, data.commits);
  away.follow(view.show, draw);
  view.show = views.settle(view.show, { data, measured, mobile: mobile.matches });
  const by = view.by ? groups.groupsFor(data, pieces, view.by) : [], sorted = Boolean(view.by) && !view.find.trim() && view.show === (mobile.matches ? "groups" : "events");
  const group = sorted ? groups.openedOf(by) : null, log = logOf(data, view.me, group?.commits);
  if (!views.known(view.show, upper) && !shows(log, view.show) && !data.commits.some(c => view.show === `commit ${c.sha}`) && !data.stages.some(s => view.show === `stage ${s.name}`)) view.show = "main";
  put($("tracking"), tracking(upper));
  $("work").hidden = false;
  const stranded = strandedFixes(data);
  const wanted = [...stranded, ...needs(data, pieces.filter(p => !stranded.some(f => f.branch === p.name)))];
  // Clear transient highlights before put compares the old rows to their replacements.
  const hovered = !$("tip").hidden && $("flow").matches(":hover") && pointed?.name;
  point();
  const matches = upper.length ? matcher(view.find) : null, looked = views.lookedAt(view.show, upper, Boolean(matches));
  // A selected view leads its column. Keep incidents and unusual measures in sight.
  const focused = !mobile.matches && !looked.quiet;
  const releases = offers(data);
  put($("overview"), focused ? overviewOf(upper, releases) : []);
  $("dials").hidden = focused && looked.key !== "dial" && !measured.some(d => d.off);
  put($("offers"), focused || looked.key === "environments" ? [] : releases.map(mobile.matches ? offeredShort : offered));
  $("find").placeholder = mobile.matches ? "Find work and events" : "Find work and events  /";
  put($("away"), away.summary(data));

  const about = pickedOf(matches, pieces);
  events.look(about, draw);
  $("about").textContent = about.work ? `about “${pieces.find(p => p.name === about.work)?.title ?? about.work}”`
    : about.commit ? `about ${short(about.commit)}` : about.run ? "about one landing run" : about.stage ? `of ${about.stage}` : view.find.trim() ? `with “${view.find.trim()}”` : "";
  const spot = spotOf(log, pieces);
  const selected = pieces.find(p => p.name === about.work);
  plan = drawStream({ flow: $("flow"), dots: $("dots"), bands: $("bands"), log: $("log"), heads: $("heads") }, data, upper, log, { chosen: matches ? null : view.show, spotted: spot?.line,
    lit: spot?.piece ? p => p === spot.piece : selected ? stackOf(selected) : group ? p => group.pieces.includes(p) : matches, lanes: groups.lanesOf(by, view.by) });
  drawNames(pieces);

  const page = { data, upper, pieces, measured, wanted, matches, by, sorted, mobile: mobile.matches };
  const sections = sectionsFor(page, view.show);
  put($("sections"), sections.primary);
  if (!sections.more.length) $("more-sections").hidePopover();
  put($("more-sections"), sections.more);
  put($("inbox"), inbox.linkTo(wanted));
  $("inbox").href = below("needs");
  $("inbox").setAttribute("aria-current", sections.name === "Inbox" ? "page" : "false");
  asked = wanted;
  views.follow(looked, data, draw);
  const content = looked.draw(page, looked.name);
  // Keep the section heading in view, including its count. More specific titles belong below it.
  const first = content[0];
  const heading = mobile.matches && !looked.quiet && !matches && first?.matches("h2") && first.firstChild?.textContent === sections.name;
  $("sheet-title").textContent = heading ? first.textContent : sections.name;
  if (heading) first.hidden = true;
  $("work").classList.toggle("picked", !looked.quiet);
  $("work").classList.toggle("finding", Boolean(matches));
  $("pane").hidden = Boolean(looked.quiet) && !content.length;
  $("close").hidden = Boolean(looked.quiet);
  $("close").lastChild.textContent = mobile.matches || matches ? "Close" : "Back to River";
  $("feed").value = ["all", "problems"].includes(view.feed) ? view.feed : "";
  put($("happened"), events.draw(spot));
  besides = Boolean(view.find.trim() || Object.keys(about).length);
  drawPanel();
  sheet(mobile.matches && !looked.quiet && !matches ? $("pane") : panel.overlay() ? $("events") : null);
  put($("list"), content);
  cursor = at;
  if (cursor) tip(plan.dots.find(d => d.piece.name === cursor && d.band === document.activeElement.dataset.show));
  else if (hovered) tip(plan.dots.find(d => d.name === hovered));
  else pointFromList();
  const history = looked.key === views.history.key;
  $("river").hidden = !history;
  drawn = history ? rows(data, view.unfold) : [];
  if (!history) return;
  $("river").classList.toggle("beside", drawn.some(r => r.lane > 0 || r.shape === "quarantine"));
  const picked = drawn[pickedRow()]?.commits;
  message.follow(view.show.startsWith("commit ") ? view.show.slice(7) : picked?.length === 1 ? picked[0].sha : "", draw);
  put($("rows"), drawn.map(r => row(data, r)));
  drawRiver($("water"), $("rows"), drawn);
}

// drawPanel shows the events or hides them. On a phone there is always one of them to see.
let besides = false; // whether the events are about something that somebody picked or searches for
function drawPanel() {
  const raised = mobile.matches && view.open.has("events"), open = !mobile.matches && panel.isOpen(besides), root = document.documentElement;
  root.classList.toggle("raised", raised);
  root.classList.toggle("paneled", open);
  $("events").hidden = !mobile.matches && !open;
  $("panel").setAttribute("aria-expanded", String(open));
  $("raise").textContent = panel.overlay() ? "Close" : raised ? "Show less" : "Events";
}

function togglePanel() {
  panel.toggle(besides);
  draw();
}

// pin keeps the river in sight while people read what is beside it, or its lower end if it
// is higher than the window. On a phone nothing is beside it.
function pin() {
  const top = document.querySelector("header").offsetHeight + 8; // that stays at the top
  $("events").style.top = mobile.matches ? "" : `${Math.max(0, document.querySelector("header").getBoundingClientRect().bottom)}px`;
  $("flow").style.top = mobile.matches ? "" : `${Math.min(top, innerHeight - $("flow").offsetHeight - 16)}px`;
}

// showProjects lists the other projects of a trib host, once.
let listed = false;
async function showProjects() {
  if (listed) return;
  listed = true;
  try {
    const reply = await fetch(below("../../projects.json"));
    if (!reply.ok) throw new Error(reply.status);
    const here = decodeURIComponent(root.pathname.split("/").at(-2));
    $("project").replaceChildren(...(await reply.json()).map(p => new Option(p.name, p.name, false, p.name === here)), new Option("All projects", ""));
    $("hosted").hidden = false;
  } catch (err) {
    console.warn("trib: no list of projects:", err);
  }
}
$("project").addEventListener("change", e => { location.href = below(e.target.value ? `../${encodeURIComponent(e.target.value)}/` : "../../"); });

function draw() {
  $("fresh").textContent = !reached ? "Loading"
    : since(reached) > 40 ? `Lost touch with trib serve ${age(since(reached))} ago` : "";
  code.follow(view.code, data?.queue?.forge?.commit_url);
  if (!data) return;
  // The view is in the address, so a reload keeps it. People choose when, because they may
  // be in the middle of something.
  $("outdated").hidden = !data.page || data.page === document.documentElement.dataset.version;
  $("problem").hidden = !data.problem;
  $("problem").textContent = data.problem ?? "";
  if (data.hosted) showProjects();
  if (!data.stages) return;
  document.title = `${data.stages.some(troubled) || data.queue?.stopped ? "✕ " : ""}${data.repo} · trib`;
  $("repo").textContent = data.repo;
  const h = headline(data);
  $("state").className = h.bad ? "bad" : "";
  put($("state"), drawHeadline(h));
  const measured = dialsOf(data);
  colorLevels($("work"), data.stages);
  const gauges = mobile.matches ? phoneDials : drawDials;
  put($("dials"), gauges(measured, dialOf(view.show), h.dial, expandedDials));
  drawWork(h.bad && !h.dial, measured);
  explained();
  put($("times"), measured.length ? [] : times(data)); // it is behind the dials
  $("more").hidden = !$("times").children.length;
  if (arrived) return;
  arrived = true;
  const opened = [...view.open].find(key => key.startsWith("piece "));
  if (opened) reveal(opened.slice(6), false);
  revealRow();
}

$("rows").addEventListener("click", e => {
  const key = e.target.closest("[data-fold]")?.dataset.fold;
  if (key == null) {
    // The list stays where it is. Picking the same again closes it.
    const to = e.target.closest("[data-show]")?.dataset.show;
    if (!to) return;
    e.stopPropagation();
    spotted = 0;
    navigation.go(to === view.show ? "main" : to);
    return draw();
  }
  navigation.fold(key);
  draw();
});
new ResizeObserver(() => { if (drawn.length) drawRiver($("water"), $("rows"), drawn); }).observe($("rows"));
let width = 0;
new ResizeObserver(() => {
  pin();
  if (width !== $("flow").clientWidth && plan) draw();
  width = $("flow").clientWidth;
}).observe($("flow"));

// fill puts the view in the fields.
function fill() {
  $("find").value = view.find;
  $("by").value = view.by;
  if ($("by").selectedIndex < 0) $("by").value = view.by = "";
  $("more").open = view.open.has("times");
}

// reveal opens a piece of work in the list, and all that it is in. It says whether it is there.
function reveal(name, remember = true) {
  const keys = [];
  const piece = [...$("list").querySelectorAll("details")].find(d => d.dataset.key === `piece ${name}`);
  for (let d = piece; d && d !== $("list"); d = d.parentElement) {
    if (!d.matches("details")) continue;
    d.open = true;
    keys.push(d.dataset.key);
  }
  if (piece) navigation.expand(keys, remember);
  piece?.scrollIntoView({ block: "nearest" });
  return piece != null;
}

const pickedRow = () => drawn.findIndex(r => r.stages?.some(s => `stage ${s.name}` === view.show) || r.commits?.some(c => `commit ${c.sha}` === view.show));

function revealRow() {
  $("rows").children[pickedRow()]?.scrollIntoView({ block: "nearest" });
}

// show lists another stretch, and one piece of work in it if that is given.
function show(key, name, options) {
  spotted = 0;
  navigation.go(key, options);
  fill();
  draw();
  $("pane").scrollTop = 0;
  if (name && reveal(name)) draw();
  // Bring details into view if they start well below the top of the river.
  else if (key !== "events" && $("pane").offsetTop > $("flow").offsetTop + $("flow").offsetHeight / 2) $("pane").scrollIntoView({ block: "start" });
}

// under returns the dot that a mouse is on.
function under(e) {
  if (!plan || e.pointerType !== "mouse") return null;
  const box = $("flow").getBoundingClientRect(), x = e.clientX - box.left, y = e.clientY - box.top;
  return plan.dots.find(d => Math.hypot(d.x - x, d.y - y) < 9);
}

// drawPromotion also puts the commit in the address, so that a link stays about that one.
function drawPromotion() {
  if (view.show === "promote" && shownCommit()) {
    navigation.promotion(shownCommit());
  }
  draw();
}

// Dials and the squares of workers explain themselves to whoever points at one. So do dials to
// whoever gets there by keyboard. A finger opens them.
let explaining = "";
function explained(key = explaining) {
  const tip = $("explain"), d = key && dialsOf(data).find(o => `dial ${o.key}` === key);
  const node = d ? $("dials").querySelector(`[data-key="${key}"]`) : key && [...$("bands").querySelectorAll("[data-tip]")].find(n => n.dataset.tip === key);
  const says = !node ? null : d ? explain(d) : explainPlace(data, key);
  explaining = says ? key : "";
  tip.hidden = !says;
  if (!says) return;
  put(tip, says);
  // Beside the squares, so that the others stay in sight.
  const beside = d ? null : node.parentElement.getBoundingClientRect();
  const box = node.getBoundingClientRect(), end = $("dials").getBoundingClientRect().right;
  tip.style.left = `${scrollX + Math.max(16, Math.min(beside ? beside.right + 12 : box.left, end - tip.offsetWidth))}px`;
  tip.style.top = `${scrollY + Math.min(beside ? box.top - 8 : box.bottom + 8, innerHeight - tip.offsetHeight - 8)}px`;
}
const placeAt = e => e.target.closest("[data-tip]")?.dataset.tip ?? "";
$("bands").addEventListener("pointerover", e => { if (e.pointerType === "mouse") explained(placeAt(e)); });
$("bands").addEventListener("pointerleave", () => explained(""));
const dialAt = e => e.target.closest(".dial")?.dataset.key ?? "";
$("dials").addEventListener("pointerover", e => { if (e.pointerType === "mouse") explained(dialAt(e)); });
$("dials").addEventListener("pointerleave", () => explained(""));
$("dials").addEventListener("focusin", e => { if (e.target.matches(":focus-visible")) explained(dialAt(e)); });
$("dials").addEventListener("focusout", () => explained(""));
addEventListener("keydown", e => { if (e.key === "Escape") explained(""); });

// A section opens in place, unless somebody wants it in another tab or window.
closeOnMove($("more-sections"));
$("more-sections").addEventListener("toggle", () => {
  if ($("more-sections").matches(":popover-open")) placeMenu($("more-sections"), $("more-button"));
});
for (const nav of [$("sections"), $("more-sections"), $("inbox")]) nav.addEventListener("click", e => {
  const to = e.target.closest("[data-show]")?.dataset.show;
  if (!to || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  if (nav === $("more-sections")) {
    nav.hidePopover();
    $("more-button").focus({ preventScroll: true });
  }
  show(to);
  if (!mobile.matches) window.scrollTo(0, 0);
});
$("overview").addEventListener("click", e => {
  const to = e.target.closest("[data-show]")?.dataset.show;
  if (to) show(to);
});
// Picking the same again lets go of it.
$("dials").addEventListener("click", e => {
  if (e.target.closest(".speed-summary")) {
    expandedDials = !expandedDials;
    draw();
    return;
  }
  const to = e.target.closest("[data-show]")?.dataset.show;
  if (!to) return;
  explained("");
  show(to === view.show && !view.find ? "events" : to);
  if (view.show === to && !mobile.matches) $("pane").scrollIntoView({ block: "nearest" });
});
$("away").addEventListener("click", e => {
  const act = e.target.closest("[data-away]")?.dataset.away;
  if (act === "all") return show("away");
  if (act !== "hide") return;
  away.seen();
  draw();
});
document.addEventListener("visibilitychange", draw);
$("tracking").addEventListener("click", e => {
  const to = e.target.closest("[data-show]")?.dataset;
  if (to) { show(to.show, to.piece); revealRow(); }
});
document.addEventListener("click", e => {
  const track = e.target.closest("[data-track]")?.dataset.track;
  if (!track) return;
  navigation.track(track);
  draw();
});
document.addEventListener("click", e => {
  const name = e.target.closest("[data-code]")?.dataset.code;
  if (!name) return;
  navigation.code(name);
  draw();
});
code.closes(() => {
  if (!view.code) return; // the back button did it
  navigation.code("");
  draw();
});
// does lets the view that somebody looks at do what they pressed in it.
const does = (node, typed) => views.lookedAt(view.show, [], false).act?.(node.dataset, typed, draw);
$("work").addEventListener("submit", e => {
  e.preventDefault();
  does(e.target, e.target.querySelector("input")?.value);
});
$("work").addEventListener("click", e => {
  const pressed = e.target.closest("button[data-do]");
  if (pressed) return void does(pressed);
  const { promote, commit } = e.target.closest("[data-promote]")?.dataset ?? {}, what = e.target.closest("[data-act]")?.dataset.act;
  if (what) return void act(what);
  if (e.target.closest("[data-release]")) return releases.act(draw);
  if (e.target.closest("[data-labels]")) {
    navigation.toggle("labels");
    return draw();
  }
  if (promote) {
    openPromotion(promote, commit ?? null, drawPromotion);
    return show("promote", null, { stage: promote });
  }
  const to = e.target.closest("[data-show]")?.dataset;
  if (!to) return;
  // A square is too small for a finger, which gets the list of all workers instead.
  const tipped = placeAt(e), one = matchMedia("(hover: hover)").matches && !mobile.matches && workerOf(tipped), place = one ? tipped : tipped && "workers";
  explained("");
  if (place) return place === view.show && !view.find ? undefined : show(place);
  const name = to.piece ?? under(e)?.piece.name;
  tip();
  // Picking the same again in the river changes nothing. Close lets go of it.
  const again = to.show === view.show && !view.find && $("flow").contains(e.target) && (!name || view.open.has(`piece ${name}`));
  if (panel.overlay()) panel.toggle(besides);
  if (!again) show(to.show, name);
  if ($("happened").contains(e.target) && !mobile.matches) $("pane").scrollIntoView({ block: "nearest" });
  revealRow();
});
// A branch can appear in several lists. Pointing at it in either view finds it in the other.
let pointed;
function point(dot) {
  if (dot === pointed) return;
  pointed = dot;
  for (const n of $("work").querySelectorAll(".pointed")) n.classList.remove("pointed");
  if (!dot) return;
  dot.node.classList.add("pointed");
  const related = stackOf(dot.piece);
  for (const t of plan.ties) if (related(t.a)) t.node.classList.add("pointed");
  for (const row of $("work").querySelectorAll("[data-work]")) {
    if (row.dataset.work === dot.piece.name) row.classList.add("pointed");
  }
}

function pointFromList() {
  const row = $("work").querySelector("[data-work]:hover") ?? $("work").querySelector("[data-work]:focus-visible");
  $("tip").hidden = true;
  point(row ? plan.dots.find(d => d.name === row.dataset.work) : undefined);
}
for (const type of ["pointerover", "pointerout", "focusin", "focusout"]) {
  $("work").addEventListener(type, e => {
    if (e.target.closest("[data-work]") && e.pointerType !== "touch") pointFromList();
  });
}

function tip(dot) {
  const tip = $("tip");
  tip.hidden = !dot;
  point(dot);
  if (!dot) { cursor = ""; return; }
  tip.replaceChildren(...tipOf(dot, plan));
  tip.style.left = `${Math.max(0, Math.min(dot.x + 10, $("flow").clientWidth - tip.offsetWidth))}px`;
  tip.style.top = `${dot.y + 12}px`;
}
$("flow").addEventListener("pointermove", e => { cursor = ""; tip(under(e)); });
$("flow").addEventListener("pointerleave", () => { if (!cursor) tip(); });
// A lane leads to its group in the list. Picking the same again lets go of it.
$("heads").addEventListener("click", e => {
  const head = e.target.closest("[data-lane]"), key = head?.dataset.lane;
  if (!head) return;
  show(mobile.matches ? "groups" : "events", null, { lane: key });
  [...$("list").querySelectorAll("details")].find(d => d.dataset.key === key)?.scrollIntoView({ block: "nearest" });
});
$("bands").addEventListener("focusout", () => tip());
$("bands").addEventListener("keydown", e => {
  const key = e.target.dataset.show;
  const dots = plan.dots.filter(d => d.band === key && d.name === d.piece.name);
  if (!dots.length) return;
  if (cursor && ["Enter", " "].includes(e.key)) {
    e.preventDefault();
    const name = cursor;
    tip();
    show(key, name);
  } else if (["ArrowLeft", "ArrowRight"].includes(e.key)) {
    e.preventDefault();
    const i = dots.findIndex(d => d.piece.name === cursor);
    const dot = e.key === "ArrowLeft" ? dots.at(i <= 0 ? -1 : i - 1) : dots[(i + 1) % dots.length];
    cursor = dot.piece.name;
    tip(dot);
  }
});
document.addEventListener("keydown", e => {
  if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.key !== "Escape" && e.target.matches("select, textarea")) return;
  if (view.code || document.querySelector(":popover-open")) return;
  if (panel.overlay()) {
    if (e.key === "Escape") { e.preventDefault(); togglePanel(); }
    return;
  }
  if (e.key === "Escape") {
    if (e.target === $("find")) e.target.blur();
    if (cursor) tip();
    else if (view.find || view.show !== "events") show("events");
    else if ($("list").querySelector(".piece[open]")) {
      for (const d of $("list").querySelectorAll(".piece[open]")) d.open = false;
    } else if (mobile.matches && view.open.has("events")) $("raise").click();
    else if (!mobile.matches && !$("events").hidden) togglePanel();
    else return;
    e.preventDefault();
  } else if (e.key === "/" && !e.target.matches("input")) {
    e.preventDefault();
    if ($("pane").classList.contains("sheet")) show("events");
    $("find").focus();
    $("find").select();
  } else if (["ArrowUp", "ArrowDown"].includes(e.key) && e.target.matches(".piece > summary, .band")) {
    const items = [...document.querySelectorAll(e.target.matches(".band") ? ".band" : ".piece > summary")].filter(n => n.getClientRects().length);
    const next = items[items.indexOf(e.target) + (e.key === "ArrowUp" ? -1 : 1)];
    if (next) { e.preventDefault(); next.focus(); }
  }
});
mobile.addEventListener("change", () => {
  if (panel.overlay()) panel.toggle(besides);
  pin();
  draw();
});
$("find").addEventListener("input", () => {
  navigation.search($("find").value);
  draw();
  const { top } = $("pane").getBoundingClientRect();
  if (view.find && (top < 0 || top > innerHeight / 2)) $("pane").scrollIntoView();
});
$("me").addEventListener("change", () => {
  navigation.highlight($("me").value);
  draw();
});
$("by").addEventListener("change", () => {
  if (navigation.groupBy($("by").value, plan?.bands)) return show("events");
  draw();
});
// This event doesn't bubble.
document.addEventListener("toggle", e => {
  const key = e.target.dataset?.key;
  if (key == null || !navigation.toggle(key, e.target.open)) return;
  if (/^(piece|author|session|folder) /.test(key)) draw(); // the events are about that one, and the river shows it
}, true);
$("list").addEventListener("change", e => {
  if (e.target.id !== "choice") return;
  navigation.promotion(e.target.value, true);
  openPromotion(view.stage, view.commit, drawPromotion);
});

$("reload").addEventListener("click", () => location.reload());
$("enter").addEventListener("click", () => location.reload()); // which asks them to sign in

// Whoever signed in is on the page itself, since the status is the same for everybody.
const { person } = document.documentElement.dataset;
showAccount(document.querySelector("header"), person);
dropdowns();
closeOnMove($("symbols"));
$("symbols").addEventListener("toggle", () => {
  if ($("symbols").matches(":popover-open")) placeMenu($("symbols"), $("key"));
});
$("sign-out").addEventListener("click", async () => {
  try {
    const reply = await fetch(below("sign-out"), { method: "POST" });
    if (!reply.ok) throw new Error(reply.status);
    location.reload();
  } catch (err) {
    console.warn("trib: not signed out:", err);
  }
});
$("close").addEventListener("click", () => show("events"));
// Going to what something in the inbox is about is reading it, also in another tab.
for (const type of ["click", "auxclick"]) $("list").addEventListener(type, e => {
  const id = e.target.closest("[data-read]")?.dataset.read;
  if (!id || e.button > 1) return;
  inbox.read(asked, id);
  draw();
});
$("feed").addEventListener("change", () => {
  navigation.feed($("feed").value);
  $("happened").scrollTop = 0;
  draw();
});
$("panel").addEventListener("click", togglePanel);
panel.resized(() => draw());
$("raise").addEventListener("click", () => {
  if (panel.overlay()) return togglePanel();
  navigation.toggle("events");
  draw();
});
$("happened").addEventListener("click", e => {
  const act = e.target.closest("[data-events]")?.dataset.events, n = Number(e.target.closest("[data-event]")?.dataset.event);
  if (act) return void events[act](draw);
  if (mobile.matches && !view.open.has("events") && !modal && e.target.closest("summary")) {
    e.preventDefault();
    navigation.toggle("events");
    navigation.toggle(e.target.closest("details").dataset.key, true);
    return draw();
  }
  if (!n || e.target.closest("ol, .what, .links")) return;
  // Highlighting can replace the summary before the browser toggles it.
  const entry = e.target.closest("details");
  if (entry) {
    if (!e.target.closest("summary")) return;
    e.preventDefault();
    spotted = entry.open ? 0 : n;
    navigation.toggle(entry.dataset.key, !entry.open);
  } else spotted = spotted === n ? 0 : n;
  draw();
  const at = $("log").querySelector(".spotted") ?? $("dots").querySelector(".pip:not(.dim)");
  if (spotted) at?.scrollIntoView({ block: "nearest" });
});
addEventListener("resize", pin);
addEventListener("scroll", pin, { passive: true });

// listen lets trib serve say when there is something new. The browser connects again by
// itself, unless it was told not to.
let told = 0;
function listen() {
  const live = new EventSource(below("live"));
  const on = (kind, act) => live.addEventListener(kind, e => {
    told = reached = Date.now();
    act?.(e.data);
    draw();
  });
  on("status", text => { data = JSON.parse(text); });
  on("happened", text => events.happened(JSON.parse(text), draw));
  on("ping");
  live.addEventListener("open", () => events.fresh(draw));
  live.addEventListener("error", () => {
    if (live.readyState === EventSource.CLOSED) setTimeout(listen, 30_000);
  });
}

// poll asks for news, but only while nobody says when there is some.
async function poll() {
  if (since(told) < 40) {
    draw();
    return void setTimeout(poll, 3000);
  }
  if (told) events.fresh(draw);
  try {
    const reply = await fetch(below("status.json"), { signal: AbortSignal.timeout(150_000) });
    const ended = Boolean(person) && reply.status === 401;
    $("signed-out").hidden = $("enter").hidden = !ended;
    $("person").hidden = !person || ended;
    if (!reply.ok) throw new Error(reply.status);
    data = await reply.json();
    reached = Date.now();
  } catch (err) {
    console.warn("trib: no update:", err);
  }
  draw();
  setTimeout(poll, 3000);
}

// arrive shows what the address says.
function arrive() {
  navigation.read();
  fill();
  if (view.show === "promote") openPromotion(view.stage, view.commit || null, drawPromotion);
  draw();
}

addEventListener("popstate", arrive);
arrive();
poll();
listen();
