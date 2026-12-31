export default {
  who: "Somebody who releases", wants: "know what is ready, what is in it and what the rest waits for", state: "environments",
  steps: [
    { press: "Releases", sees: ["Say which card was declined", "3 commits · passed performance", "2 commits waiting for qa"] },
    { press: "Review release", sees: ["Review what goes to production", "Passed performance and 4 checks", "3 changes", "Missing check evidence on 1 change", "What is newer isn’t ready for production: 2 commits waiting for qa."] },
    { press: "Promote to production", sees: ["production will run 00030003 instead of 00060006.", "Not now", "Promote 00030003 to production"] },
  ],
};
