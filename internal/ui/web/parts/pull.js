// Says which pull requests a landed commit came from, and who approved them.
import { el, isWeb, list, plural } from "../words.js";
import { icon } from "./icon.js";

// alone says that only its author approved it, so nobody else has reviewed it.
const alone = ({ by, approved = [] }) => approved.length === 1 && approved[0] === by;

// approvalOf says who approved it.
export function approvalOf(p) {
  const { by, approved = [] } = p;
  if (!approved.length) return "";
  if (alone(p)) return `approved by its author, ${by}`;
  return `approved by ${list(approved)}`;
}

// pullsShort is what a line has room for.
export function pullsShort({ pulls = [] }) {
  if (pulls.length > 1) return plural(pulls.length, "pull request");
  const [p] = pulls;
  return p ? [`#${p.number}`, alone(p) ? "self-approved" : p.approved?.length ? "approved" : ""].filter(Boolean).join(" ") : "";
}

// pullLink leads to a pull request, if its address is one of the web.
export function pullLink(p, text) {
  if (!isWeb(p.url)) return el("span", "", text);
  const a = el("a", "", text, " ", icon("leaves"));
  a.href = p.url;
  return a;
}

// pullsOf has a line for each.
export const pullsOf = ({ pulls = [] }) => pulls.map(p => el("p", "detail", pullLink(p, `Pull request #${p.number}`), approvalOf(p) ? ` ${approvalOf(p)}` : ""));
