import { short } from "../samples.js";

export default {
  who: "Somebody whose release failed", wants: "know what happened and what runs now", state: "deployFailed",
  steps: [
    { sees: [`Deploying ${short(0)} to production failed`, "the new version never answered", `production runs ${short(5)}`] },
    { press: "Details", sees: [`Running ${short(5)}`, `Deploying ${short(0)} failed`, "Roll back"] },
  ],
};
