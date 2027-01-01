export default {
  who: "Somebody who answers for payments", wants: "know what the risk hook holds, why, and what they have to do", state: "busy",
  steps: [
    { sees: ["Retry failed refunds until the bank has answered", "Needs somebody from the payments team", "high risk: changes how money is paid back"] },
    { leads: ["Review #37", "https://forge.example/shop/pull/37"] },
    { press: "To approve", sees: ["Retry failed refunds until the bank has answered"] },
    { press: "Retry failed refunds until the bank has answered", sees: ["Needs somebody from the payments team", "tested by itself", "View code"] },
  ],
};
