// What needs people, as an inbox. Something is new until somebody opens it in this browser, and
// new again once it asks for something else. It leaves by itself when nobody has to do anything
// about it, so there is nothing to put away.
import { root } from "./address.js";
import { icon } from "./parts/icon.js";
import { dot, line, reason } from "./parts/line.js";
import { el, isWeb } from "./words.js";

const place = `inbox ${root.pathname}`;

// idOf is what somebody opened: the work, what is asked about it, and since when.
export const idOf = n => [n.key, n.asks, n.pull?.state, n.piece?.at].filter(Boolean).join(" ");

function opened() {
  try {
    return JSON.parse(localStorage.getItem(place)) ?? [];
  } catch {
    return [];
  }
}


// newOf is what of it nobody opened here yet.
export const newOf = (wanted, was = opened()) => wanted.filter(n => !was.includes(idOf(n)));

// read remembers that somebody opened one of them, or all without an id. It forgets what isn't
// in there any more.
export function read(wanted, id) {
  const was = opened();
  localStorage.setItem(place, JSON.stringify(wanted.map(idOf).filter(i => !id || i === id || was.includes(i))));
}

// linkTo is what the link to the inbox has in it, at the top of the page. Its number stands out
// while something in there is new.
export function linkTo(wanted, fresh = newOf(wanted)) {
  const n = fresh.length, number = wanted.length ? el("span", n ? "count new" : "count", String(wanted.length)) : null;
  return [icon("inbox"), el("span", "name", "Inbox"), number, n ? el("span", "unseen", `, ${n} new`) : null];
}

const away = n => n.pull && isWeb(n.pull.url);

// leads makes a link or a button lead to what a person has to look at.
function leads(n, node) {
  node.dataset.key = n.key;
  node.dataset.read = idOf(n);
  if (n.piece) node.dataset.work = n.piece.name;
  if (away(n)) node.href = n.pull.url;
  else if (n.promote) {
    node.type = "button";
    node.dataset.promote = n.promote;
    node.dataset.commit = n.commit;
  } else {
    node.type = "button";
    node.dataset.show = n.pull ? "review" : n.to;
    if (n.open) node.dataset.open = n.open;
    if (n.piece) node.dataset.piece = n.piece.name;
  }
  return node;
}

function ask(n, fresh) {
  const end = leads(n, el(away(n) ? "a" : "button", "go", n.pull ? `Review #${n.pull.number}` : n.action || "View details", away(n) ? icon("leaves") : null));
  const by = reason(n.why, n.note);
  return line("li", { sign: dot(n.look), title: fresh ? [n.title, el("span", "unseen", ", new")] : n.title, by, end, loud: true }, fresh ? "new" : "");
}

export function inbox(wanted, fresh = newOf(wanted)) {
  const head = el("h2", "", "Inbox", wanted.length ? el("span", "number", ` ${wanted.length}`) : null);
  if (!wanted.length) return [head, el("p", "none", "Nothing needs anybody right now.")];
  const all = el("button", "fold", "Mark all as read");
  all.type = "button";
  all.dataset.do = all.dataset.key = "read";
  return [head, el("ul", "attention", ...wanted.map(n => ask(n, fresh.includes(n)))), fresh.length > 1 ? all : null].filter(Boolean);
}
