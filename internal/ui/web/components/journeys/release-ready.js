import { short } from "../samples.js";

export default {
  who: "Somebody who releases", wants: "know what is ready, what is in it and what the rest waits for", state: "environments",
  steps: [
    { press: "Releases", sees: ["3 commits", `${short(2)} · passed performance`, "2 commits waiting for qa"] },
    { press: "Review", sees: ["Review what goes to production", "Passed performance and 4 checks", "3 changes", "Missing check evidence on 1 change", "What is newer isn’t ready for production: 2 commits waiting for qa."] },
    { press: "Promote to production", sees: [`production will run ${short(2)} instead of ${short(5)}.`, "Not now", `Promote ${short(2)} to production`] },
  ],
};
