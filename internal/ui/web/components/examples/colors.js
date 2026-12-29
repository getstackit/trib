import { el } from "../../words.js";
import { snapshot } from "../samples.js";
import { sheet } from "./tools.js";

// What each variable is for. One that is missing here still shows up, without a text.
export const uses = { surface: "Behind related actions and fields", ground: "Behind everything", ink: "Text", quiet: "Text that says more about something", line: "Lines between things", edge: "Around what people can press or type in", bed: "The line of events, empty bars and places", shoal: "The river, and notices", raised: "Menus, lists and what explains something, above the page", "raised-edge": "Around what is above the page", "raised-picked": "What somebody points at in a menu", shade: "The shadow of what is above the page", hollow: "Work that isn’t handed over",
  picked: "Behind what is picked or pointed at", new: "Commits that no stage has passed", water: "What is running or queued", done: "What has landed or passed", tag: "Behind the name of a stage", link: "Links", good: "Added lines, in a diff or as a number, and only those",
  first: "Work that was put first", hotfix: "Hotfixes", bad: "Failed", "bad-ground": "Behind what failed", press: "The filled button", "on-press": "The words on it",
  "hotfix-fill": "Behind the name of a hotfix", "bad-fill": "Behind the name of a stage that failed", rim: "The ring of a dot, where checks haven’t passed yet", "lane-1": "Whose work it is, first of four", "lane-2": "Whose work it is, second of four", "lane-3": "Whose work it is, third of four", "lane-4": "Whose work it is, last of four", used: "What people use now, in the history",
  late: "Slow, but not broken", "late-ground": "Behind what is slow" };

function colors(box) {
  const root = sheet.cssRules[0].style, names = [...root].filter(n => n.startsWith("--") && root.getPropertyValue(n).includes("light-dark("));
  const levels = snapshot().stages.map((s, i) => [`--level-${i}`, `Level of ${s.name}`, ""]);
  box.append(el("div", "swatches", ...[...names.map(n => [n, uses[n.slice(2)] ?? "Not described yet", root.getPropertyValue(n).replace(/^\s*light-dark\((.*)\)$/, "$1")]), ...levels].map(([name, use, value]) => {
    const paint = el("div", "paint", el("i", "light"), el("i", "dark"));
    paint.style.setProperty("--paint", `var(${name})`);
    return el("div", "swatch", paint, el("b", "", name), el("div", "", use), value ? el("code", "", value) : null);
  })));
}

export default {
  name: "Colors",
  about: "The variables in styles/names.css, light on the left and dark on the right. A stage is gray, and the last one with an environment is black.",
  draw: colors,
};
