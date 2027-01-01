import { message } from "../../parts/message.js";
import { messages, shaOf, titles } from "../samples.js";

const says = (of, title) => message(JSON.parse(messages(new URLSearchParams({ of }))), title);

export default {
  name: "Message",
  about: "What a commit says, below its title. Lines that were broken for a terminal are joined.",
  code: "parts/message.js",
  examples: [
    ["One commit", () => says(shaOf(0), titles[0])],
    ["Several landed as one", () => says(shaOf(1), titles[1])],
  ],
};
