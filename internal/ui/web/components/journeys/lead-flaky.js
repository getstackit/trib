export default {
  who: "Somebody who looks after the tests", wants: "find those that fail at random and what they cost", state: "busy",
  steps: [
    { press: "Tests", sees: ["failed at random, which cost", "Fail at random", "TestCheckoutRetriesThePaymentUntilTheBankAnswers"] },
    { press: "TestCheckoutRetriesThePaymentUntilTheBankAnswers", sees: ["Mute"] },
  ],
};
