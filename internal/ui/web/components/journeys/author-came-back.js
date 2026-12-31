export default {
  who: "Somebody whose work came back", wants: "find out why and how to fix it", state: "busy",
  steps: [
    { press: "Handed back", sees: ["Read stock from the new API", "test failed", "conflicts with main at 0001ab12 in checkout/basket.go"] },
    { press: "Read stock from the new API", sees: ["Run trib explain -only stock/api", "View code"] },
    { press: "Output", sees: ["stock_test.go:42: got 3, want 4"] },
  ],
};
