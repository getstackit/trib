export default {
  who: "Somebody whose release went wrong", wants: "go back to the version before", state: "healthy",
  steps: [
    { press: "Releases" },
    { press: "Roll back", sees: ["Roll back production", "Send receipts as plain text too"] },
    { press: "Review", sees: ["Takes away 2 changes", "The changes stay on main"] },
  ],
};
