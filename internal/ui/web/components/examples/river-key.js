import { riverKey } from "../../stream.js";
import { above, own } from "./tools.js";

export default {
  name: "River key",
  code: "#symbols",
  examples: [
    ["", () => above(own("#symbols", riverKey))],
  ],
};
