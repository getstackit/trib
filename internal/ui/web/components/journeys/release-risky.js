export default {
  who: "Somebody who releases", wants: "hear how risky a version is before they promote it", state: "signedOff",
  steps: [
    { sees: ["5 commits for production", "risk: 2 of 5 changes touch payments"] },
    { press: "Review", sees: ["Review what goes to production", "risk"] },
  ],
};
