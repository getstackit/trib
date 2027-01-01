export default {
  who: "Somebody who releases", wants: "know why a hook refused a version", state: "refusedByHook",
  steps: [
    { sees: ["5 commits for production", "Sign-off said no", "refunds are paid twice in the test shop."] },
    { press: "Details", sees: ["sign-off · failed"], hides: ["Review"] },
  ],
};
