import { button, own, place } from "./tools.js";

export default {
  name: "Notices",
  about: "About the page itself, above everything else.",
  code: "#outdated #signed-out #problem #tracking",
  examples: [
    ["The page is out of date", () => own("#outdated")],
    ["The sign-in ended", () => own("#signed-out")],
    ["Something went wrong", () => own("#problem", n => { n.textContent = "git fetch: could not read from the remote repository"; })],
    ["Following a branch", () => place("div", "tracking", button("fold", "Following pay/wallet · In progress"), button("fold", "Stop following"))],
  ],
};
