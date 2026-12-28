// @ts-check
// What was released to an environment.
import { act, follow, stageOf, view } from "../releases.js";

export default {
  key: "releases",
  named: true,
  here: (page, name) => Boolean(stageOf(page.data, `releases ${name}`)),
  follow,
  act({ do: what }, _, changed) { if (what === "older") act(changed); },
  draw: (page, name) => view(name),
};
