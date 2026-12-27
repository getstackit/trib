// Draws the start of a commit's hash. It leads to the commit where people can see it, if there is
// an address of that.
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
