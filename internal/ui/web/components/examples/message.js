import { message } from "../../parts/message.js";
import { messages } from "../samples.js";

const says = (of, title) => message(JSON.parse(messages(new URLSearchParams({ of: of.repeat(10) }))), title);

export default {
  name: "Message",
  about: "What a commit says, below its title. Lines that were broken for a terminal are joined.",
  code: "parts/message.js",
  examples: [
    ["One commit", () => says("0001", "Show delivery dates in the basket")],
    ["Several landed as one", () => says("0002", "Cache the price list")],
  ],
};
