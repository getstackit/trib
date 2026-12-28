// What needs people.
import { inbox, read } from "../inbox.js";

let wanted = [];

export default {
  key: "needs",
  act: (_, __, draw) => {
    read(wanted);
    draw();
  },
  draw: page => inbox(wanted = page.wanted),
};
