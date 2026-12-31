export default {
  who: "Whoever is on call", wants: "notice that trib itself has stopped", state: "silent",
  steps: [
    { sees: ["Trib watch has gone quiet", "Look at the machine that runs trib watch.", "Nothing lands until it is back."], hides: ["lands in about"] },
    { press: "Inbox", sees: ["Trib watch has gone quiet", "Look at the machine that runs trib watch."] },
  ],
};
