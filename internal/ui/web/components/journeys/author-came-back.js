import { short } from "../samples.js";

export default {
  who: "Somebody whose work came back", wants: "find out why and how to fix it", state: "busy",
  steps: [
    { press: "Handed back", sees: ["Read stock from the warehouse API instead of the nightly import", "test failed", `conflicts with main at ${short(5)} in checkout/basket.go`] },
    { press: "Read stock from the warehouse API instead of the nightly import", sees: ["Run trib explain -only stock/api", "View code"] },
    { press: "Output", sees: ["stock_test.go:42: got 3, want 4"] },
  ],
};
