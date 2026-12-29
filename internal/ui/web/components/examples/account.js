import { above, own } from "./tools.js";

export default {
  name: "Account",
  about: "Who signed in, with a menu for signing out. With less room the name is in the menu.",
  code: "parts/account.js, parts/pop.css",
  examples: [
    ["Its menu", () => above(own("#account"))],
  ],
};
