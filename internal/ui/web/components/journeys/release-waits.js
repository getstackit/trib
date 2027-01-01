import { short } from "../samples.js";

export default {
  who: "Somebody who releases", wants: "know what a version still needs, and whether they have to do it", state: "releaseProof",
  steps: [
    { press: "Releases", sees: [`Needed before ${short(0)} can go to production`, "A landed change · waiting", "somebody has to land one", "A full check · running", "You needn’t do anything"], hides: ["Review"] },
  ],
};
