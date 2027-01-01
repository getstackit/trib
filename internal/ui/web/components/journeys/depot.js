export default {
  who: "Whoever runs the workers", wants: "see how often checks reused builds or tool caches", state: "depot",
  steps: [
    { press: "Workers", sees: ["2 hits in 4 lookups"] },
    { press: "Depot", sees: ["Hit rate", "50%", "Build time avoided", "Depot unavailable", "Shared storage"] },
  ],
};
