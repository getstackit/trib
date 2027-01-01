import { short } from "../samples.js";

export default {
  who: "Somebody who releases", wants: "hear that a version is ready without looking for it", state: "environments",
  steps: [
    { sees: ["3 commits for production", `${short(2)} · passed performance`] },
    { press: "Review", sees: ["Review what goes to production", "Promote to production"] },
  ],
};
