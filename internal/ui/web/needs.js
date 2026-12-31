// What needs somebody, the first thing on the page. An ask leaves by itself once nobody has to do
// anything about it.
import { more } from "./lists.js";
import { icon } from "./parts/icon.js";
import { dot, line, reason } from "./parts/line.js";
import { el, isWeb } from "./words.js";

const away = n => n.pull && isWeb(n.pull.url);

// leads makes a link or a button lead to what a person has to look at.
function leads(n, node) {
  node.dataset.key = n.key;
  if (n.piece) node.dataset.work = n.piece.name;
  if (away(n)) node.href = n.pull.url;
  else if (n.promote) {
    node.type = "button";
    node.dataset.promote = n.promote;
    node.dataset.commit = n.commit;
  } else {
    node.type = "button";
    node.dataset.show = n.pull ? "review" : n.to;
    if (n.piece) node.dataset.piece = n.piece.name;
  }
  return node;
}

function ask(n) {
  const end = leads(n, el(away(n) ? "a" : "button", "go", n.pull ? `Review #${n.pull.number}` : n.action || "Details", away(n) ? icon("leaves") : null));
  return line("li", { sign: dot(n.look), title: n.title, by: reason(n.why, n.note), end, loud: true });
}

const list = asks => el("ul", "attention", ...asks.map(ask));

// needsYou lists the first few of them, so that a phone shows the river below them. Said is whether
// the headline says what is broken already.
export function needsYou(wanted, { most = Infinity, said = false } = {}) {
  if (!wanted.length) return [el("h2", "", said ? "Nothing else needs you" : "Nothing needs you")];
  const rest = wanted.slice(most);
  return [el("h2", "", "Needs you", el("span", "number", ` ${wanted.length}`)), list(wanted.slice(0, most)),
    rest.length ? more("rest of needs", `Show ${rest.length} more`, list(rest)) : null].filter(Boolean);
}
