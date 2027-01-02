export default {
  who: "A writer", wants: "approve the current submission or start a discussion", state: "approvals", person: "ann",
  steps: [
    { press: "To approve", sees: ["trib.yaml needs approval", "View code", "PR #57", "Open a pull request"], hides: ["Stack of", "earlier submission"] },
    { press: "View code", sees: ["trib.yaml needs approval", "Needs approval", "checkout/basket.go"] },
    { press: "Close", sees: ["Approve in TRIB"] },
    { press: "Request changes", sees: ["What needs to change", "Send back", "Cancel", "can read your feedback"] },
    { press: "Cancel", hides: ["Send back"] },
    { press: "Approve in TRIB", sees: ["on page to land on main once checks pass?", "Cancel"] },
    { press: "Cancel", hides: ["once checks pass?"] },
    { press: "Give the page check longer", sees: ["1 earlier submission", "1 agent session", "Follow branch"], hides: ["session-1", "waits for an approval"] },
  ],
};
