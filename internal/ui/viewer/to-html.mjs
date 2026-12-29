// The library writes the colors of code as style attributes, which the page's security header
// forbids. Here they get another name, and entry.mjs sets them from there.
import { attributeFor as attribute, hastToHtml as write } from "./node_modules/@pierre/diffs/dist/utils/hastToHtml.js";

// In the text of the code a < is escaped, so each of these is a real tag.
const tag = /<[a-z][\w-]*(?:\s+[\w:-]+(?:="[^"]*"|='[^']*'|=[^\s"'>]+)?)*\s*\/?>/gi;
export function attributeFor(...of) {
  const is = attribute(...of);
  return is?.name === "style" ? { ...is, name: "data-style" } : is;
}
export const hastToHtml = tree => write(tree).replace(tag, t => t.replace(/(\s)style=/g, "$1data-style="));
