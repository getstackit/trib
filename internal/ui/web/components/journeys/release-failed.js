export default {
  who: "Somebody whose release failed", wants: "know what happened and what runs now", state: "deployFailed",
  steps: [
    { sees: ["Deploying 00010001 failed: the new version never answered."] },
    { press: "Inbox", sees: ["Deploying 00010001 to production failed", "production runs 00060006"] },
    { press: "View details", sees: ["Running 00060006", "Deploying 00010001 failed", "Review release", "Roll back"] },
  ],
};
