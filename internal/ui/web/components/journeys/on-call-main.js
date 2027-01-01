import { short } from "../samples.js";

export default {
  who: "Whoever is on call", wants: "know what broke main and what to do", state: "found",
  steps: [
    { sees: ["test failed on main", "for 9m", `says ${short(1)} broke it`, `Fix or revert ${short(1)}.`, "staging and production still run what passed."] },
    { press: "What test printed", sees: ["prices_test.go:18: got 900, want 1000", "Cache the price list for an hour instead of until midnight", "broke test"] },
    { press: "Cache the price list for an hour instead of until midnight", sees: ["sam", "View code"] },
  ],
};
