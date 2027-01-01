import { named, session } from "../samples.js";

export default {
  who: "Somebody who runs many agents", wants: "see how the work of each is going", state: "busy",
  steps: [
    { type: session(named.lee, 0).session, sees: ["Read stock from the warehouse API instead of the nightly import", "test failed"] },
    { press: "Close" },
    { choose: ["by", "session"], sees: ["By session"] },
    { press: "Read stock from the warehouse API instead of the nightly import", sees: ["Read stock from the warehouse API instead of the nightly import", `codex …${session(named.lee, 0).session.slice(-6)} · 1 handed back`] },
  ],
};
