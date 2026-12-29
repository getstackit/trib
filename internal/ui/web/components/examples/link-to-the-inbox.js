import { idOf as askedOf, linkTo, newOf } from "../../inbox.js";
import { needs, piecesOf } from "../../work.js";
import { states } from "../samples.js";
import { own } from "./tools.js";

const inboxLink = (data, opened = () => []) => () => own("#inbox", n => {
  const d = data(), wanted = needs(d, piecesOf(d));
  n.append(...linkTo(wanted, newOf(wanted, opened(wanted).map(askedOf))).filter(Boolean));
});

export default {
  name: "Link to the inbox",
  about: "With how much needs people. The number stands out while something of that is new.",
  code: "inbox.js linkTo",
  examples: [
    ["Something new", inboxLink(states.busy)],
    ["All of it was opened", inboxLink(states.busy, all => all)],
    ["Empty", inboxLink(states.healthy)],
  ],
};
