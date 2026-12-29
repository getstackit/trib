// Draws what commits say about themselves.
import { el } from "../words.js";

// paragraphsOf joins the lines that somebody broke to fit a terminal, so that they fit here. Lists
// and what is indented keep their lines.
export const paragraphsOf = body => body.split(/\n\s*\n/).filter(p => p.trim())
  .map(p => p.trimEnd().replace(/(?<=\S)[ \t]*\n(?=[^\s>|#*+-]|[*+-]\S)(?!\d+[.)] )/g, " "));

// message takes the commits that are behind a line, and the title that this has already.
export function message(commits, title) {
  if (commits.problem) return el("p", "detail", commits.problem);
  // The title of one that says no more is as good as the one it landed with.
  const says = commits.length > 1 ? commits : commits.filter(c => c.body);
  return says.length ? el("div", "message", ...says.map(c => el("div", "", c.title === title ? null : el("p", "about-it", c.title), ...paragraphsOf(c.body ?? "").map(p => el("p", "", p))))) : null;
}
