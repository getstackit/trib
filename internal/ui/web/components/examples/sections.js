import { dialsOf } from "../../dials.js";
import { sectionsFor } from "../../sections.js";
import { states } from "../samples.js";
import { above, place } from "./tools.js";

const sectionExample = (show, mobile = false) => {
  const data = states.busy(), { primary, more } = sectionsFor({ data, measured: dialsOf(data), mobile }, show);
  const menu = place("div", "more-sections", ...more);
  menu.className = "pop";
  return [place("nav", "sections", ...primary), above(menu)];
};

export default {
  name: "Sections",
  about: "Where people can go. Each opens beside the river, or over it on a phone, and only shows if there is something in it.",
  code: "sections.js",
  examples: [
    ["In the river", () => sectionExample("events")[0]],
    ["Behind a dial", () => sectionExample("dial wait")[0]],
    ["Phone", () => sectionExample("events", true)[0]],
    ["More sections", () => sectionExample("events", true)[1]],
    ["Without environments, dials or workers", () => place("nav", "sections", ...sectionsFor({ data: { stages: [] }, measured: [] }, "main").primary)],
  ],
};
