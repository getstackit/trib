// Lists the projects. Their names and addresses, and all that their pages say, only ever go on
// the page as text.
import { searchBox } from "./page/interactions/search.js";
import { move, shortcuts } from "./page/interactions/shortcuts.js";
import { showAccount, signIn } from "./page/parts/account.js";
import { ask, asked as asksOf, at, calm, course, landed } from "./home.js";
import { el } from "./page/words.js";

const $ = id => document.getElementById(id);
const image = "ghcr.io/getstackit/trib-worker:latest";
let projects = null;
const states = new Map(); // what each project's page last said, by name
let connected = false;    // whether the connected accounts were asked for
const asked = new Set();  // projects that someone is about to remove

const search = searchBox({
  projects: () => (projects ?? []).map(({ name, problem }) => ({ name, problem, base: new URL(at(name), import.meta.url), data: states.get(name) })),
});
function closeSearch() {
  $("find").value = "";
  $("browse").classList.remove("editing");
  $("find").blur();
  ($("begin-search").offsetWidth ? $("begin-search") : $("shortcuts")).focus();
}
$("end-search").addEventListener("click", closeSearch);
shortcuts(() => [["/", "Search or jump to"], ["j ↓", "Next project"], ["k ↑", "Previous project"]], e => {
  if (e.key === "/") { e.preventDefault(); $("begin-search").click(); }
  if (e.key === "Escape" && $("browse").contains(e.target)) { e.preventDefault(); closeSearch(); }
  if (["j", "k", "ArrowDown", "ArrowUp"].includes(e.key)) move(e, "#projects h2 a");
});

function say(problem) {
  $("problem").hidden = !problem;
  $("problem").textContent = problem;
}

// send changes something, and shows how things are then.
async function send(method, name, body) {
  try {
    const reply = await fetch(`projects/${encodeURIComponent(name)}`, { method, body: body && JSON.stringify(body) });
    say(reply.ok ? "" : await reply.text());
    if (reply.ok) await look();
    return reply.ok;
  } catch (err) {
    say(`trib didn't answer: ${err.message}`);
    return false;
  }
}

function button(label, className, act) {
  const b = el("button", className, label);
  b.type = "button";
  b.addEventListener("click", act);
  return b;
}

function workerCommand(p) {
  const at = new URL(p.work.path, location.href).href;
  return `docker run -d --restart unless-stopped --name trib-${p.name} \\\n  -e TRIB_WATCHER=${at} \\\n  -e TRIB_WORK_PASSWORD=${p.work.password} \\\n  ${image}`;
}

function worker(p) {
  if (p.work.automatic) return el("section", "", el("h3", "", "Checks"),
    el("p", "detail", "Workers pick up this project automatically. Try a draft before committing trib.yaml to main."));

  const command = workerCommand(p);
  const copy = button("Copy", "", async () => {
    await navigator.clipboard.writeText(command);
    copy.textContent = "Copied";
  });
  return el("section", "", el("h3", "", "Worker"),
    el("p", "detail", "Checks only run on workers. Start one on any machine with Docker. It gets this project's code and nothing of the others. Treat the password like a key."),
    el("pre", "", command), copy);
}

function setup(p) {
  const trial = el("a", "", "Try checks on a worker");
  trial.href = `projects/${encodeURIComponent(p.name)}/try`;
  const checks = worker(p);
  const forge = p.state?.forge_adapter;
  checks.append(el("div", "presses", trial));
  return el("div", "setup", checks,
    el("section", "", el("h3", "", "Landing"),
      el("p", "detail", p.landing ? "trib land merges finished work into main once it passes." : "trib only checks main. If you turn landing on, trib land merges finished work into main once it passes."),
      forge === undefined ? null : el("p", "detail", forge
        ? `The ${forge} adapter tracks pull requests alongside trib land.`
        : "Use trib land to submit work. Pull requests, reviews and comments are ignored until you set adapters.forge in trib.yaml."),
      el("div", "presses", button(p.landing ? "Turn landing off" : "Turn landing on", "", () => send("PUT", p.name, { url: p.url, landing: !p.landing, connection: p.connection })))),
    el("section", "", el("h3", "", "Remove"),
      el("p", "detail", "trib stops looking after it. The repository stays as it is."),
      el("div", "presses", ...(asked.has(p.name)
        ? [button(`Remove ${p.name}`, "drop", async () => { asked.delete(p.name); await send("DELETE", p.name); }),
          button("Keep it", "", () => { asked.delete(p.name); draw(); })]
        : [button("Remove …", "drop", () => { asked.add(p.name); draw(); })]))));
}

function heading(p) {
  const link = el("a", "", p.name), s = p.state, workers = s?.queue?.worker?.pool?.workers;
  link.href = at(p.name);
  link.dataset.focus = `link ${p.name}`;
  const said = p.problem ? p.problem === "starting" ? "starting" : "not running" : !s ? "loading" : s.problem ? s.problem : !s.stages ? "nothing is known yet" : [calm(s), p.landing ? "" : "only checks main", workers && !workers.length && s.queue.worker.pool.wanted == null ? "no workers yet" : ""].filter(Boolean).join(" · ");
  return el("div", "of", el("h2", "", link), said ? el("span", "detail", said) : null);
}

function settings(p, open) {
  // If its trib watch runs elsewhere, there is nothing to set up here.
  if (!p.work) return null;
  const summary = el("summary", "", "Set up"), more = el("details", "", summary, el("p", "detail", p.url), setup(p));
  summary.dataset.focus = `setup ${p.name}`;
  more.dataset.name = p.name;
  more.open = open.has(p.name);
  return more;
}

function draw() {
  if (!projects) return;
  const open = new Set([...document.querySelectorAll("details[open]")].map(d => d.dataset.name));
  const focused = document.activeElement?.dataset?.focus;
  const all = projects.map(p => ({ ...p, state: p.problem ? null : states.get(p.name) })), asks = asksOf(all);
  $("fresh").textContent = "";
  $("add").hidden = projects.some(p => !p.work);
  if (!$("add").hidden && !connected) connections();
  $("needed").replaceChildren(...asks.length ? [el("h2", "", "Needs attention", asks.length > 1 ? el("span", "number", ` ${asks.length}`) : null), el("ul", "attention", ...asks.map(ask))] : []);
  $("projects").replaceChildren(...all.map(p => el("li", "", heading(p), ...p.state?.stages ? [course(p.name, p.state), landed(p.name, p.state)] : [], settings(p, open))));
  if (focused) document.querySelector(`[data-focus="${CSS.escape(focused)}"]`)?.focus();
}

// Whoever signed in is on the page itself.
const { person, guest } = document.documentElement.dataset;
showAccount(document.querySelector("header"), person);
$("enter").hidden = guest === undefined;
$("enter").addEventListener("click", signIn);
$("sign-out").addEventListener("click", async () => {
  try {
    const reply = await fetch("sign-out", { method: "POST" });
    if (!reply.ok) throw new Error(reply.status);
    location.reload();
  } catch (err) {
    say(`You’re still signed in: ${err.message}`);
  }
});

async function look() {
  try {
    const reply = await fetch("projects.json", { signal: AbortSignal.timeout(20_000) });
    const ended = Boolean(person) && reply.status === 401;
    $("enter").hidden = guest === undefined && !ended;
    $("person").hidden = !person || ended;
    if (ended) {
      $("fresh").textContent = "You’re signed out, so nothing here changes any more";
      return;
    }
    if (!reply.ok) throw new Error(await reply.text());
    const list = await reply.json();
    const changed = projects?.map(p => p.name).join() !== list.map(p => p.name).join();
    projects = list;
    if (changed) search.refresh();
    await Promise.all(projects.filter(p => !p.problem).map(async p => {
      try {
        const reply = await fetch(`p/${encodeURIComponent(p.name)}/status.json`, { signal: AbortSignal.timeout(20_000) });
        if (reply.ok) states.set(p.name, await reply.json());
      } catch { /* the next look may work */ }
    }));
  } catch (err) {
    $("fresh").textContent = "Lost touch with trib host";
    console.warn("trib: no update:", err);
    return;
  }
  draw();
}

// nameOf makes a name out of an address: the last part, without .git.
const nameOf = url => url.replace(/\/+$/, "").replace(/\.git$/, "").split(/[/:]/).pop().toLowerCase().replace(/[^a-z0-9_-]+/g, "-").replace(/^[-_]+/, "");

$("add").addEventListener("submit", async e => {
  e.preventDefault();
  const url = $("url").value.trim();
  if (await send("PUT", nameOf(url) || "project", { url, landing: false })) $("url").value = "";
});

// connections lists what the connected accounts have. Finding out takes a while, so it only
// happens when the page opens and when someone comes back to it.
async function connections() {
  connected = true;
  let all;
  try {
    const reply = await fetch("connections.json");
    if (!reply.ok) throw new Error(await reply.text());
    all = await reply.json();
  } catch (err) {
    console.warn("trib: no connections:", err);
    return;
  }
  $("connect").hidden = !all.can;
  $("connections").replaceChildren(...all.connections.map(c => {
    const pick = el("select", ""), add = button("Add", "go", async () => {
      const r = c.repositories.find(r => r.url === pick.value);
      if (r) await send("PUT", nameOf(r.url) || "project", { url: r.url, landing: false, connection: c.id });
    });
    pick.id = `of-${c.id}`;
    pick.append(...c.repositories.map(r => new Option(r.name, r.url)));
    const label = el("label", "", `Repositories of ${c.name}`), manage = el("a", "", "Choose which ones trib can see");
    label.htmlFor = pick.id;
    manage.href = c.manage;
    const forget = button("Disconnect", "forget", async () => {
      try {
        const reply = await fetch(`connections/${encodeURIComponent(c.id)}`, { method: "DELETE" });
        say(reply.ok ? "" : await reply.text());
        await connections();
      } catch (err) {
        say(`trib didn't answer: ${err.message}`);
      }
    });
    return el("div", "", el("div", "presses", label, c.repositories.length ? pick : null, c.repositories.length ? add : null, forget),
      el("p", "detail", c.problem || (c.repositories.length ? "" : "It can't see any repositories yet. "), manage));
  }));
}
addEventListener("focus", () => { if (connected) connections(); });

// Keep release discovery independent of the project list. A slow update
// check must never hold up somebody looking for a failed check.
async function updates() {
  const box = $("update");
  try {
    const reply = await fetch("update.json", { signal: AbortSignal.timeout(30_000) });
    if (!reply.ok || reply.status === 204) return;
    const { current, latest, guide, notes, can_apply, submitted } = await reply.json();
    if (!latest) {
      box.replaceChildren();
      return;
    }
    const release = el("a", "", "Release notes"), how = el("a", "", "Upgrade instructions");
    release.href = notes;
    how.href = guide;
    const actions = el("div", "presses", release, how);
    const title = el("h2", "", `TRIB ${latest} is available`);
    const detail = el("p", "detail", `You’re running ${current}. Review the release notes before upgrading.`);
    box.replaceChildren(title, detail, actions);
    function accepted() {
      title.textContent = `Requested TRIB ${latest}`;
      detail.textContent = "Follow both deployments and reload Projects when Host restarts.";
      apply.remove();
    }
    const apply = button(`Update both to ${latest}`, "go", async () => {
      if (!confirm(`Update Host and Worker from ${current} to ${latest}? Back up the Host volume and wait for checks and landings to finish first. Both services will restart. Only the image tags will change.`)) return;
      apply.disabled = true;
      try {
        const result = await fetch(`update/${encodeURIComponent(latest)}`, { method: "POST", headers: { "X-Trib-Update": current } });
        if (result.ok) accepted();
        else detail.textContent = await result.text();
      } catch {
        detail.textContent = "Lost touch with Host. Check both deployments before trying again.";
      }
    });
    if (submitted) accepted();
    else if (can_apply) actions.prepend(apply);
  } catch { /* An unavailable release service needn't interrupt the dashboard. */ }
}
updates();
setInterval(updates, 3_600_000);

async function keepLooking() {
  // Not while someone selects the command.
  if (getSelection().isCollapsed) await look();
  setTimeout(keepLooking, 10_000);
}
keepLooking();
