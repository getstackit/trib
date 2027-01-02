// Draws status.json. Everything in it came from someone's commit, so it only
// ever goes on the page as text.
import { searchBox } from "./interactions/search.js";
import { focusDetails, keyboard } from "./interactions/keyboard.js";
import { raised, sheet } from "./interactions/sheets.js";
import { placeAt, tooltips } from "./interactions/tooltips.js";
import { riverControls } from "./interactions/river.js";
import { highlight } from "./flow.js";
import { matcher } from "./lists.js";
import { updates } from "./live.js";
import * as events from "./events.js";
import { below, root } from "./address.js";
import { showAccount, signIn } from "./parts/account.js";
import { below as placeMenu, closeOnMove, dropdowns } from "./parts/pop.js";
import * as away from "./away.js";
import * as code from "./code.js";
import { dialsOf, paceOf } from "./dials.js";
import { dials as drawDials } from "./parts/dials.js";
import { headline as drawHeadline } from "./parts/headline.js";
import * as panel from "./panel.js";
import { put, times } from "./parts.js";
import { upperOf } from "./work.js";
import { logOf, refreshLog } from "./log.js";
import { model } from "./model.js";
import { pickedRow } from "./render.js";
import * as render from "./render.js";
import { refreshBands, riverKey } from "./stream.js";
import { workerOf } from "./workers.js";
import { colorLevels, drawRiver } from "./river.js";
import { headline, troubled } from "./rows.js";
import * as navigation from "./view.js";
import * as views from "./views.js";
import { age, short, since } from "./words.js";

const { view } = navigation;
const $ = id => document.getElementById(id);
let data, reached = 0, drawn = [], plan, arrived = false;
let spotted = 0; // the number of the event that someone picked

const mobile = matchMedia("(max-width: 899px)");
const river = riverControls(() => plan, mobile, show, focusDetails);
const explained = tooltips(() => data);
keyboard({ mobile, show, river, togglePanel });
let current, section;

function describe(about, pieces) {
  const find = view.find.trim();
  $("about").textContent = about.work ? `about “${pieces.find(p => p.name === about.work)?.title ?? about.work}”`
    : about.commit ? `about ${short(about.commit)}` : about.run ? "about one landing run" : about.stage ? `of ${about.stage}` : find ? `with “${find}”` : "";
}

// drawWork draws the river of all work and the list beside it.
function drawWork(h, measured) {
  if (!view.show) navigation.start("events");
  away.follow(view.show, draw);
  const page = current = model(data, view, measured, mobile.matches, Boolean(away.since()));
  view.show = page.view.show;
  const { pieces, matches, looked, about } = page;
  $("work").hidden = false;
  const restore = river.beforeDraw();
  // Speed has them all. Elsewhere only what is off is worth a look, and on a phone not below what is worse.
  const speed = looked.key === "dial";
  put($("dials"), drawDials(speed ? measured : h.bad && mobile.matches ? [] : measured.filter(d => d.off), speed ? looked.name : "", h.dial));
  $("pace").textContent = h.bad || speed || data.queue?.pause ? "" : paceOf(measured);
  render.overview(page);
  events.look(about, feed);
  describe(about, pieces);
  const spot = render.spotOf(page, spotted);
  plan = render.stream(page, spot);
  section = render.sections(page);
  views.follow(looked, data, draw);
  const content = render.content(page, section);
  $("feed").value = ["all", "problems"].includes(view.feed) ? view.feed : "";
  // Keep a review and going back the same width as Releases. Its events are still available on request.
  besides = !["promote", "rollback"].includes(looked.key) && Boolean(view.find.trim() || Object.keys(about).length);
  drawPanel();
  drawEvents(spot);
  sheet(mobile.matches && !looked.quiet && !matches ? $("pane") : panel.overlay() ? $("events") : null);
  put($("list"), content);
  restore();
  drawn = render.historyRows(page, draw);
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

// drawEvents draws none while they are hidden, since there can be thousands of elements in them.
const drawEvents = spot => put($("happened"), $("events").hidden ? [] : events.draw(data, spot));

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
let listed = false, projects = [], projectName = "";
async function showProjects() {
  if (listed) return;
  listed = true;
  try {
    const reply = await fetch(below("../../projects.json"));
    if (!reply.ok) throw new Error(reply.status);
    projectName = decodeURIComponent(root.pathname.split("/").at(-2)) || data.repo;
    const all = await reply.json();
    $("project").replaceChildren(...all.map(p => new Option(p.name, p.name, false, p.name === projectName)), new Option("All projects", ""));
    projects = all.filter(p => p.name !== projectName).map(({ name, problem }) => ({ name, problem, base: below(`../${encodeURIComponent(name)}/`) }));
    projects.push({ name: "All projects", base: below("../../"), home: true });
    search.refresh();
    $("hosted").hidden = false;
  } catch (err) {
    console.warn("trib: no list of projects:", err);
  }
}
$("project").addEventListener("change", e => { location.href = below(e.target.value ? `../${encodeURIComponent(e.target.value)}/` : "../../"); });

function freshness() {
  const text = !reached ? "Loading"
    : since(reached) > 40 ? `Lost touch with trib serve ${age(since(reached))} ago` : "";
  if ($("fresh").textContent !== text) $("fresh").textContent = text;
}

// A run uses events for its checks and its place on the river.
function feed() {
  if (spotted || view.show === "checking" || view.show.startsWith("run ")) draw();
  else if (data?.stages) drawEvents(null);
  search.draw();
}

let painted = 0;
export function tick() {
  freshness();
  if (!data?.stages || document.hidden) return;
  // Most ages are in minutes. Running checks also show seconds.
  if (Date.now() - painted >= 30_000) return draw();
  if (!current || current.data !== data) return;
  const { looked, pieces } = current;
  // A clock tick can replace both the focused band and its highlighted row.
  const restore = river.hasCursor() ? river.beforeDraw() : null;
  const moving = plan.lanes.some(l => l.how === "moving");
  if (plan.bands.some(b => b.elapsed || b.batches?.length || b.workers) || data.queue?.worker?.pool) {
    current.upper = upperOf(data, pieces, view.show);
    refreshBands($("bands"), data, current.upper, plan);
    explained();
  }
  if (moving) {
    current.log = logOf(data, view.me, current.group?.commits);
    if (refreshLog($("log"), current.log, plan)) redrawStream();
  }
  if (looked.key === views.history.key) drawn = render.historyRows(current, draw);
  if (["stretch", "run", "worker", "workers", "output"].includes(looked.key)) {
    views.follow(looked, data, draw);
    put($("list"), render.content(current, section));
  }
  restore?.();
}

function draw() {
  painted = Date.now();
  freshness();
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
  drawWork(h, measured);
  search.draw();
  explained();
  put($("times"), measured.length ? [] : times(data)); // it is behind the dials
  $("more").hidden = !$("times").children.length;
  if (arrived) return;
  arrived = true;
  if (/^n:\d+$/.test(view.find) || view.show === "events" && view.feed === "all") {
    if (mobile.matches && !view.open.has("events")) $("raise").click();
    else if ($("events").hidden) togglePanel();
  }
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
function redrawStream() {
  const restore = river.beforeDraw();
  plan = render.stream(current, render.spotOf(current, spotted));
  restore();
}

let width = 0;
new ResizeObserver(() => {
  pin();
  if (width !== $("flow").clientWidth && current?.data === data && plan) {
    redrawStream();
  }
  width = $("flow").clientWidth;
}).observe($("flow"));

// fill puts the view in the fields.
function fill() {
  $("find").value = view.find;
  if (!view.find) $("browse").classList.remove("editing");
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

function revealRow() {
  $("rows").children[pickedRow(drawn)]?.scrollIntoView({ block: "nearest" });
}

// show lists another stretch, and one piece of work in it if that is given.
function show(key, name, options) {
  spotted = 0;
  navigation.go(key, { ...options, piece: name });
  fill();
  draw();
  $("pane").scrollTop = 0;
  if (name && reveal(name)) draw();
  // Bring details into view if they start well below the top of the river.
  else if (key !== "events" && $("pane").offsetTop > $("flow").offsetTop + $("flow").offsetHeight / 2) $("pane").scrollIntoView({ block: "start" });
}

// A section opens in place, unless somebody wants it in another tab or window.
for (const nav of [$("sections"), $("front")]) nav.addEventListener("click", e => {
  const to = e.target.closest("[data-show]")?.dataset.show;
  if (!to || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  show(to);
  if (!mobile.matches) window.scrollTo(0, 0);
});
$("state").addEventListener("click", e => {
  const { show: to, open } = e.target.closest("[data-show]")?.dataset ?? {};
  if (!to) return;
  show(to);
  if (open && navigation.toggle(open, true)) draw();
  revealRow();
});
$("dials").addEventListener("click", e => {
  const to = e.target.closest("[data-show]")?.dataset.show;
  if (!to) return;
  e.stopPropagation(); // On phones the dials are inside the open sheet.
  explained("");
  if (to !== view.show || view.find) show(to);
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
const does = (node, typed) => current?.looked.act?.(node.dataset, typed, draw);
$("work").addEventListener("submit", e => {
  e.preventDefault();
  does(e.target, e.target.querySelector("input, textarea")?.value);
});
$("work").addEventListener("click", e => {
  const pressed = e.target.closest("button[data-do]");
  if (pressed) return void does(pressed);
  const { promote, commit } = e.target.closest("[data-promote]")?.dataset ?? {};
  if (e.target.closest("[data-labels]")) {
    navigation.toggle("labels");
    return draw();
  }
  if (promote) {
    show("promote", null, { stage: promote, commit });
    $("list").querySelector('[data-key="release-title"]')?.focus();
    return;
  }
  const to = e.target.closest("[data-show]")?.dataset;
  if (!to) return;
  // A square is too small for a finger, which gets the list of all workers instead.
  const tipped = placeAt(e), one = matchMedia("(hover: hover)").matches && !mobile.matches && workerOf(tipped), place = one ? tipped : tipped && "workers";
  explained("");
  if (place) return place === view.show && !view.find ? undefined : show(place);
  const name = to.piece ?? river.under(e)?.piece.name;
  river.tip();
  // Picking the same again in the river changes nothing. Close lets go of it.
  const again = to.show === view.show && !view.find && $("flow").contains(e.target) && (!name || view.open.has(`piece ${name}`));
  if (panel.overlay()) panel.toggle(besides);
  const fromRiver = !e.detail && $("flow").contains(e.target);
  if (!again) show(to.show, name);
  if (fromRiver) focusDetails();
  if (to.show === "environments") $("close").focus({ preventScroll: true });
  if ($("happened").contains(e.target) && !mobile.matches) $("pane").scrollIntoView({ block: "nearest" });
  revealRow();
});
mobile.addEventListener("change", () => {
  if (panel.overlay()) panel.toggle(besides);
  pin();
  draw();
});
const search = searchBox({
  projects: () => projects,
  current: text => current && { page: current, name: projectName || data.repo, base: root, events: events.results(text) },
  beforeOpen: () => { if ($("pane").classList.contains("sheet")) show("events"); },
  visit: item => {
    show(item.show, item.piece);
    if (item.show === "events") $("front").focus();
    else if (item.piece || item.show.startsWith("commit ")) focusDetails(item.piece);
    else $("close").focus();
  },
  submit: () => {
    const heading = $("list").querySelector("h2");
    if (heading) {
      heading.tabIndex = -1;
      heading.focus();
    }
  },
});
$("end-search").addEventListener("click", () => {
  if (view.find) show("events");
  $("browse").classList.remove("editing");
  $("begin-search").focus();
});
$("find").addEventListener("input", () => {
  navigation.search($("find").value);
  if (!current || current.data !== data) draw();
  else if (current.matches && view.find.trim() && !spotted && !current.about.work && !view.show.startsWith("run ")) {
    const restore = river.beforeDraw();
    current.view.find = view.find;
    current.matches = matcher(view.find);
    highlight(plan, current.matches, view.track);
    events.look(current.about, feed);
    describe(current.about, current.pieces);
    drawEvents(null);
    put($("list"), render.content(current, section));
    restore();
  } else drawWork(headline(data), current.measured);
  const { top } = $("pane").getBoundingClientRect();
  if (view.find && !(mobile.matches && document.activeElement === $("find")) && (top < 0 || top > innerHeight / 2)) $("pane").scrollIntoView();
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
  if (key.startsWith("rest ") && current) put($("list"), render.content(current, section));
  else if (/^(piece|author|session|folder) /.test(key)) draw(); // the events are about that one, and the river shows it
}, true);

$("reload").addEventListener("click", () => location.reload());
$("enter").addEventListener("click", signIn);

// Whoever signed in is on the page itself, since the status is the same for everybody.
const { person, guest } = document.documentElement.dataset;
showAccount(document.querySelector("header"), person);
$("enter").hidden = guest === undefined;
dropdowns();
riverKey($("symbols"));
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
$("close").addEventListener("click", () => {
  const searching = Boolean(view.find);
  show("events");
  if (searching) ($("begin-search").offsetWidth ? $("begin-search") : $("find")).focus();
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
  if (mobile.matches && !view.open.has("events") && !raised() && e.target.closest("summary")) {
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

function session(ended) {
  $("signed-out").hidden = !(person && ended);
  $("enter").hidden = guest === undefined && !(person && ended);
  $("person").hidden = !person || ended;
}

// arrive shows what the address says.
function arrive() {
  navigation.read();
  fill();
  draw();
}

addEventListener("popstate", arrive);
arrive();
updates({
  status: snapshot => { data = snapshot; },
  session, events, draw, feed, tick,
  reached: time => { reached = time; freshness(); },
});
