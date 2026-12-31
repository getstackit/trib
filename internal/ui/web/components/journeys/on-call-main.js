export default {
  who: "Whoever is on call", wants: "know what broke main and what to do", state: "found",
  steps: [
    { sees: ["test failed on main", "for 9m", "says 00020002 broke it", "Fix or revert 00020002.", "staging and production still run what passed."] },
    { press: "Inbox", sees: ["test failed on main", "Fix or revert 00020002."] },
    { press: "View output", sees: ["prices_test.go:18: got 900, want 1000", "Cache the price list", "broke test"] },
    { press: "Cache the price list", sees: ["sam", "View code"] },
  ],
};
