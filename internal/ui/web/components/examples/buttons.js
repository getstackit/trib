import { short } from "../samples.js";
import { el } from "../../words.js";
import { button } from "./tools.js";

export default {
  name: "Buttons",
  about: "Only a promotion is a filled button, so that it stands out. Everything else is a quiet one or a link.",
  code: ".go .fold",
  examples: [
    ["Promotion", () => { const b = button("go", `Promote ${short(0)} to production`); b.dataset.do = "yes"; return b; }],
    ["Quiet", () => el("div", "attention", button("go", "See why"))],
    ["Link", () => button("fold", "Release history")],
    ["Link that can’t be used", () => button("fold", "Following pay/wallet · No recent activity", { disabled: true })],
  ],
};
