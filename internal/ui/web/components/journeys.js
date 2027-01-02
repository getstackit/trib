// Goes through the page as one kind of person would, by the words on it, and says where they get stuck.
// Unlike taps.js, which presses every control, a journey has a question that the page has to answer.
//
// Each is a file in journeys/, which whole.html?journey=NAME opens in its state. Those that begin with host- are for
// projects.html. A step does one thing, if any, and then the page has to say what it sees:
//   press   the words on what they press     type    what they search for
//   choose  a select and its value           leads   the words on a link, and the address it goes to
//   sees    what the page has to say         hides   what it may not say
import { until } from "./drawn.js";

const $ = id => document.getElementById(id);
const plain = text => text.replace(/\s+/g, " ").trim();

// top is what somebody can read: a sheet covers the page, and a drawer both.
const visible = selector => [...document.querySelectorAll(selector)].find(n => n.checkVisibility());
const top = () => visible("dialog[open]") ?? visible("#pane.sheet") ?? document.body;
const said = () => plain(top().innerText);

// named finds what says exactly these words, or else the first that begins with them or has them.
function named(words, among = "a, button, summary") {
  const all = [...top().querySelectorAll(among)].filter(n => n.checkVisibility() && plain(n.innerText).includes(words));
  return all.find(n => plain(n.innerText) === words) ?? all.find(n => plain(n.innerText).startsWith(words)) ?? all[0];
}

async function press(words) {
  // On a phone some sections are behind More.
  if (!named(words) && $("more-button")?.checkVisibility()) {
    $("more-button").click();
    await until(() => named(words));
  }
  const node = named(words);
  if (!node) return `nothing to press says “${words}”`;
  node.scrollIntoView({ block: "center" });
  const { left, top: y, width, height } = node.getBoundingClientRect(), at = document.elementFromPoint(left + width / 2, y + height / 2);
  if (!node.contains(at)) return `“${words}” is covered`;
  at.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
}

async function take(step) {
  if (step.press) return press(step.press);
  if (step.type != null) {
    if ($("begin-search").checkVisibility()) $("begin-search").click();
    $("find").value = step.type;
    $("find").dispatchEvent(new Event("input"));
  }
  if (step.choose) {
    const [id, value] = step.choose;
    $(id).value = value;
    $(id).dispatchEvent(new Event("change"));
  }
  if (step.leads) {
    const [words, to] = step.leads;
    if (named(words, "a")?.href !== to) return `no link says “${words}” and leads to ${to}`;
  }
}

export async function walked({ who, wants, steps }) {
  const stuck = (i, why) => [`${who} wants to ${wants}, but at step ${i + 1} ${why}`];
  for (const [i, step] of steps.entries()) {
    const why = await take(step);
    if (why) return stuck(i, why);
    const missing = () => (step.sees ?? []).filter(words => !said().includes(words));
    if (!await until(() => !missing().length)) return stuck(i, `the page doesn’t say “${missing()[0]}”`);
    const wrong = (step.hides ?? []).find(words => said().includes(words));
    if (wrong) return stuck(i, `the page says “${wrong}”`);
  }
  return [];
}

// journey reads the one that the address asks for, if it does.
export async function journey(asked) {
  const name = asked.get("journey");
  return name ? (await import(`./journeys/${name}.js`)).default : null;
}
