// @ts-check
// What ran in an environment before, to go back to.
import { act, canGoBack, follow, view } from "../rollback.js";

export default {
  key: "rollback",
  named: true,
  instead: "environments",
  here: (page, name) => canGoBack(page.data.stages.find(s => s.name === name)),
  about: name => ({ stage: name }),
  follow,
  act({ do: what }, _, changed) { if (what === "older") act(changed); },
  draw: (page, name) => view(page.data, name),
};
