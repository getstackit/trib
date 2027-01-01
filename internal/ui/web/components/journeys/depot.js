export default {
  who: "Whoever runs the workers", wants: "see how often checks reused builds", state: "depot",
  steps: [
    { press: "Workers", sees: ["2 of 4 builds restored"] },
    { press: "Depot", sees: ["Hit rate", "50%", "Build time avoided", "Depot unavailable", "Shared storage"] },
  ],
};
