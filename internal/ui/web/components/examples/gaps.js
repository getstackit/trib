import { el } from "../../words.js";

function gaps(box) {
  const lines = [["--near", "Within a line, or from a heading to its list"], ["--beside", "Above and below each line of a list"], ["--between", "Between things in a row"], ["--around", "Around and between boxes"], ["--apart", "Between groups"], ["--far", "Between sections"], ["--indent", "From the edge to the text, with the dot in between"]].map(([name, use]) => {
    const bar = el("i", ""), li = el("li", "", el("code", "", name), bar, el("span", "detail", use));
    Object.assign(li.style, { display: "grid", gridTemplateColumns: "9rem 3.5rem 1fr", alignItems: "center", padding: "var(--beside) 0" });
    Object.assign(bar.style, { width: `var(${name})`, height: "1rem", background: "var(--water)" });
    return li;
  });
  box.append(el("ul", "", ...lines));
  for (const li of lines) li.firstChild.append(`, ${li.children[1].offsetWidth}px`);
}

export default {
  name: "Gaps",
  about: "The closer two things are, the more they belong together.",
  examples: [
    ["", gaps],
  ],
};
