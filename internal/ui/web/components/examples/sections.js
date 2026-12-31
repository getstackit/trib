import { dialsOf } from "../../dials.js";
import { sectionsFor } from "../../sections.js";
import { states } from "../samples.js";
import { place } from "./tools.js";

const sectionExample = (show) => {
  const data = states.busy(), { links } = sectionsFor({ data, measured: dialsOf(data) }, show);
  return place("nav", "sections", ...links);
};

export default {
  name: "Sections",
  about: "Where people can go. Each opens beside the river, or over it on a phone, and only shows if there is something in it.",
  code: "sections.js",
  examples: [
    ["In the river", () => sectionExample("events")],
    ["Behind a dial", () => sectionExample("dial wait")],
    ["Without channels, dials or workers", () => place("nav", "sections", ...sectionsFor({ data: { stages: [] }, measured: [] }, "main").links)],
  ],
};
