// Draws the start of a commit's hash. It leads to the commit where people can see it, if there is
// an address of that. Its code opens in a drawer of the page itself.
import { el, isWeb, short } from "../words.js";
import { icon } from "./icon.js";

export function commit(sha, url) {
  if (!isWeb(url)) return el("span", "sha", short(sha));
  const a = el("a", "sha", short(sha), " ", icon("leaves"));
  a.href = url;
  return a;
}

// commitURL puts a hash in the address that an adapter gave for commits.
export const commitURL = (address, sha) => address && sha ? address.replaceAll("{commit}", sha) : "";

// opens is a button for the code of a commit, of work by the name of its branch, or of all
// between two of either, as "a..b".
export function opens(name, label = "View code") {
  const b = Object.assign(el("button", "fold", label), { type: "button" });
  b.dataset.code = name;
  b.dataset.key = `code ${name}`;
  return b;
}
