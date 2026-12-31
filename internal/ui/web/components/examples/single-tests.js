import * as tests from "../../tests.js";
import { tested } from "../samples.js";
import { answers, listed, looking, opened } from "./tools.js";

const all = (more, open = ".none", data = { mutes: true }) => () => looking({}, () => listed(opened(open, tests.listOf(tested(more), data))));

// asking is what a test is like once somebody pressed Mute, or sent it.
const asking = (what, answer) => async () => {
  const { check, group, name } = tested().random[0];
  answers.mute = answer;
  await tests.act({ do: what, about: JSON.stringify({ check, group, name }) }, "mended in cart/clock", () => {});
  const node = all({ muted: [], slower: [], skipped: [] }, "[data-key^='test test TestWork']")();
  await tests.act({ do: "no", about: "" }, "", () => {});
  return node;
};

export default {
  name: "Single tests",
  about: "Those that need a look, by what somebody would do about them. In the chart each dot is a run, and those that failed are black.",
  code: "tests.js listOf",
  examples: [
    ["All", all()],
    ["One opened", all({}, "[data-key^='test test TestWork']")],
    ["A muted one opened", all({}, "[data-key^='test test TestCart']")],
    ["Mute ending soon", all({}, "[data-key^='test test TestMail']")],
    ["A previous failure", all({}, "[data-key='previous failures'], [data-key^='inactive test TestCart']")],
    ["Many never run, some in several checks", all({ muted: [], random: [], skipped: ["one", "two", "three", "four", "five", "six", "seven", "eight"].flatMap(n => ["test", "races"].map(check => ({ ...tested().skipped[0], check, name: `TestPrints/${n}` }))) })],
    ["Asking why", asking("why")],
    ["It was refused", asking("mute", null)],
    ["Waiting for trib watch", all({ muted: [] }, "[data-key^='test test TestWork']", { mutes: true, muting: [tested().random[0]] })],
    ["No trib watch asks", all({}, "[data-key^='test test TestWork'], [data-key^='test test TestCart']", {})],
    ["Nothing to do", all({ flaky: 0, wasted: 0, muted: [], inactive: [], random: [], slower: [], skipped: [] })],
  ],
};
