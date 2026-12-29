import { more } from "../../lists.js";
import { el } from "../../words.js";

const folded = (open = false) => {
  const node = more("example", "Output", el("pre", "", "--- FAIL: TestBasket (0.02s)\n    basket_test.go:41: got 2 items, want 3"));
  node.open = open;
  return node;
};

export default {
  name: "Folded text",
  about: "What is hidden until people ask for it.",
  code: "lists.js more",
  examples: [
    ["Closed", () => folded()],
    ["Open", () => folded(true)],
  ],
};
