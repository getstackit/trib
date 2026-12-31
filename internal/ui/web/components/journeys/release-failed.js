export default {
  who: "Somebody whose release failed", wants: "know what happened and what runs now", state: "deployFailed",
  steps: [
    { sees: ["Deploying 00010001 failed: the new version never answered."] },
    { press: "Releases", sees: ["Running 00060006", "Deploying 00010001 failed", "Review release", "Roll back"] },
  ],
};
