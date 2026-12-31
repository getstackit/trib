export default {
  who: "Somebody whose work has landed", wants: "know whether people have it yet", state: "busy",
  steps: [
    { type: "#28", sees: ["1 match", "Cache the price list", "in staging"], hides: ["in production"] },
    { type: "00070007", sees: ["1 match", "in production"] },
    { type: "declined", sees: ["1 match", "Say which card was declined"] },
    { press: "Say which card was declined", sees: ["00030003", "landed in 3m 50s", "in staging"] },
  ],
};
