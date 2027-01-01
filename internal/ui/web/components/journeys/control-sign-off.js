import { short } from "../samples.js";

export default {
  who: "Somebody who signs off releases", wants: "see that a version waits for them", state: "signOff",
  steps: [
    { sees: ["5 commits for production", "Sign-off is missing", "Ann Lindqvist or Jo Park has to approve it in the release sheet."] },
    { press: "Details", sees: [`Needed before ${short(0)} can go to production`, "sign-off · waiting"], hides: ["Review"] },
  ],
};
