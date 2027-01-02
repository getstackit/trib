// Shows what a commit, a piece of work or a release changes in the files, in a drawer above the
// page. What it shows comes from code.json. The library that draws and colors it is large, so
// the browser only gets that once somebody opens the drawer.
import { below } from "./address.js";
import { commit } from "./parts/commit.js";
import { icon } from "./parts/icon.js";
import { line } from "./parts/line.js";
import { stats } from "./parts/stats.js";
import { age, el, plural, short, since } from "./words.js";

let drawer = document.getElementById("code");
// How many lines are drawn before anybody asks for more, over all files.
const atFirst = 1500;
let shown = "", address = "", known = null, opener = null, files = [];

const beside = () => localStorage.getItem("beside") === "yes";

async function ask(path, params) {
  const reply = await fetch(below(`${path}?${new URLSearchParams(params)}`), { signal: AbortSignal.timeout(60_000) });
  if (!reply.ok) throw new Error((await reply.text()).trim() || reply.status);
  return reply;
}

// follow opens the drawer on what the view says, or closes it. Links is the address of commits.
export async function follow(name, links = "") {
  if (links !== address) {
    address = links;
    if (known) drawAbout();
  }
  if (name === shown) return;
  shown = name;
  known = null;
  files = [];
  if (!name) return drawer.close();
  if (!drawer.open) {
    opener = document.activeElement;
    draw([el("p", "none", "Loading")]);
    drawer.showModal();
  } else draw([el("p", "none", "Loading")]);
  try {
    const [code, library] = await Promise.all([ask("code.json", { of: name }).then(r => r.json()), import("./vendor/diffs.js")]);
    if (shown !== name) return;
    await drawCode(code, library);
  } catch (err) {
    if (shown === name) draw([el("p", "why", `Can’t show the code: ${err.message}`)]);
  }
}

// drawCode puts the code in the drawer, or in another node as an example.
export async function drawCode(code, library, node = drawer) {
  drawer = node;
  known = { ...code, files: library.filesOf(code.diff) };
  draw(content(library));
  drawer.scrollTop = 0;
  await fill();
}

// restore gives the focus back to what opened the drawer, which may have been drawn again since.
function restore() {
  const again = opener?.isConnected ? opener : [...document.querySelectorAll("[data-key]")].find(n => n.dataset.key === opener?.dataset.key);
  again?.focus({ preventScroll: true });
  opener = null;
}

const press = (label, act) => {
  const b = Object.assign(el("button", "fold", label), { type: "button" });
  b.addEventListener("click", () => act(b));
  return b;
};

function draw(parts) {
  const title = el("h2", "", known ? known.title : "Code"), sides = press(beside() ? "One column" : "Side by side", b => {
    localStorage.setItem("beside", beside() ? "no" : "yes");
    b.textContent = beside() ? "One column" : "Side by side";
    for (const f of files) f.drawn?.split(beside());
  });
  title.id = "code-title";
  sides.className = "fold sides";
  drawer.replaceChildren(el("div", "above", title, known?.files.length ? sides : null, press("Close", () => drawer.close?.())), el("div", "inside", el("div", "about"), ...parts));
  if (known) drawAbout();
}

// drawAbout says whose code it is. The address of commits can come after the code did.
function drawAbout() {
  const { from, to, range, branch, author, time, files } = known, sum = what => files.reduce((n, f) => n + f[what], 0);
  const link = sha => commit(sha, address && address.replaceAll("{commit}", sha));
  drawer.querySelector(".about").replaceChildren(el("p", "detail", ...range ? [link(from), " → "] : [], link(to), branch ? ` · ${branch}` : "",
    range ? "" : ` · ${author} · ${age(since(time))} ago`), files.length ? el("p", "detail", stats({ files: files.length, added: sum("added"), cut: sum("cut") })) : "");
}

function content(library) {
  const approval = known.approval, paths = new Set(approval?.files);
  const needs = f => paths.has(f.name) || paths.has(f.was);
  const count = known.files.filter(needs).length;
  const notice = approval ? el("div", "code-review", icon("review"), el("strong", "decision", approval.reason),
    count > 1 ? el("span", "detail", `${plural(count, "file")} marked below`) : null) : null;
  if (!known.files.length) return [notice, el("p", "none", known.cut ? "This changes too much to show here." : "The files are the same.")];
  // Somebody can close the drawer while this still draws.
  const code = known;
  let room = atFirst;
  files = known.files.map(file => {
    const label = needs(file) ? el("span", "approval-label", "Needs approval") : null;
    const change = file.was ? `was ${file.was}` : ["new", "deleted"].includes(file.type) ? file.type : "";
    const box = el("div", "lines"), node = el("details", label ? "file flagged" : "file",
      line("summary", { sign: icon("down"), title: file.name, by: [label, change], end: stats({ added: file.added, cut: file.cut }) }), box);
    const f = { file, node, box, draw() {
      if (f.drawn || !node.open) return;
      if (!file.diff.hunks.length) return box.replaceChildren(el("p", "detail", file.was ? "Only its name changed." : "It has no lines to show."));
      f.drawn = library.show(box, file, { split: beside(), load: code.cut && file === code.files.at(-1) ? null : () => whole(code, file) });
    } };
    // What is long stays closed, unless it is all there is.
    if (file.lines <= room || known.files.length === 1) {
      node.open = true;
      room -= file.lines;
    }
    node.addEventListener("toggle", f.draw);
    return f;
  });
  return [notice, ...files.map(f => f.node), known.cut ? el("p", "why", "There is more, which is too long to show here.") : null];
}

// fill draws the open files one after the other, so that the first is there at once.
async function fill() {
  const mine = files;
  for (const f of mine) {
    if (mine !== files) return;
    f.draw();
    await new Promise(requestAnimationFrame);
  }
}

// whole gets a file before and after, for whoever wants to see more of what is around a change.
async function whole({ from, to }, file) {
  const get = async (commit, path) => ({ name: path, contents: await (await ask("file.txt", { commit, path })).text() });
  const [oldFile, newFile] = await Promise.all([get(from, file.was || file.name), get(to, file.name)]);
  return { oldFile, newFile };
}

// closes does what is needed once somebody closed the drawer, whichever way they did.
export function closes(then) {
  drawer.addEventListener("close", () => {
    then();
    restore();
  });
  // What is beside the drawer is the page, which they want back.
  drawer.addEventListener("click", e => { if (e.target === drawer && e.clientX < drawer.getBoundingClientRect().left) drawer.close(); });
}
