// Shows the whole page in one of the states of samples.js, such as whole.html?state=busy&away. It
// is the page itself, only what it asks trib serve for is made up. With at=releases/production it is
// at that address, where @2 is the third newest commit, and with journey=reviewer it is in the state that this one of journeys/ needs.
import { calmFaults, faultsOf, filled, pageFaults, report } from "./design.js";
import { Answer, drawn } from "./drawn.js";
import { matching } from "../related.js";
import { journey, walked } from "./journeys.js";
import { checkHeartbeats, connect } from "./live.js";
import { pressed } from "./taps.js";
import { code, events, file, landedBefore, logged, messages, missed, named, released, reviewed, shaOf, states, tested, workload } from "./samples.js";

history.replaceState(null, "", location.search.replace(/@(\d+)/g, (_, n) => shaOf(+n)) || location.pathname);
const asked = new URLSearchParams(location.search), broken = [];
addEventListener("error", e => broken.push(`Broken: ${e.message}`));
addEventListener("unhandledrejection", e => broken.push(`Broken: ${e.reason}`));
const trip = await journey(asked);
if (trip) asked.set("state", trip.state);
if (trip?.person) asked.set("person", trip.person);
if (trip?.away) asked.set("away", "");

const html = await (await fetch("../index.html")).text(), page = new DOMParser().parseFromString(html, "text/html");
for (const image of page.images) image.setAttribute("src", new URL(image.getAttribute("src"), new URL("../", location)));
document.body.replaceChildren(...page.body.childNodes);
document.documentElement.style.colorScheme = asked.get("theme") ?? "";

if (asked.has("guest")) document.documentElement.dataset.guest = document.documentElement.dataset.looks = "";
if (asked.has("person")) document.documentElement.dataset.person = named[asked.get("person")];
// aboutOf returns what happened to a commit or to a piece of work, as trib serve does.
function aboutOf(all, commit, work) {
  if (!commit && !work) return all;
  return all.filter(matching({ commit, work }, all));
}
const count = Number(asked.get("benchmark"));
const benchmark = [100, 500, 1000].includes(count);
const data = benchmark ? workload(count) : (states[asked.get("state")] ?? states.busy)();
data.hosted = asked.has("hosted"); // with other projects beside it
const log = [...events.activity, ...events.single, ...events.steps, ...events.runs, ...logged()].toSorted((a, b) => new Date(b.time) - new Date(a.time) || b.n - a.n).map((e, i, all) => ({ ...e, n: all.length - i }));
const answers = {
  "status.json": data,
  "events.json": asked => JSON.stringify({ events: aboutOf(log, asked.get("commit"), asked.get("work")), more: !asked.get("commit") && !asked.get("work") }),
  "manifest.json": asked => JSON.stringify(reviewed(data, asked.get("commit"))),
  "releases.json": released(data),
  "code.json": asked.get("state") === "approvals" ? code({ approval: { reason: "trib.yaml needs approval", files: ["trib.yaml"] },
    diff: "diff --git a/trib.yaml b/trib.yaml\n--- a/trib.yaml\n+++ b/trib.yaml\n@@ -1 +1 @@\n-timeout: 30s\n+timeout: 60s\n" + code().diff }) : code(),
  "file.txt": file,
  "message.json": messages,
  "history.json": landedBefore(),
  "tests.json": tested(),
  "away.json": missed(),
  mute: "taken",
  approve: "taken",
  "request-changes": "taken",
  "projects.json": [{ name: "shop" }, { name: "returns-and-refunds" }],
};
// With away, somebody looks who wasn't here for three hours.
localStorage.setItem(`seen ${new URL("../", location).pathname}`, JSON.stringify(asked.has("away") ? { last: Date.now() - 3 * 3600e3 } : null));
localStorage.removeItem("events panel");
localStorage.removeItem("beside");
let polls = 0;
globalThis.fetch = async path => {
  // With ended, somebody's sign-in ends after the page has opened.
  if (asked.has("ended") && String(path).endsWith("status.json") && polls++) return new Answer("sign in first", { status: 401 });
  const answer = answers[String(path).split("?")[0].split("/").at(-1)];
  if (typeof answer === "function") return new Answer(answer(new URL(path).searchParams));
  return answer == null ? new Answer("not here", { status: 404 }) : new Answer(typeof answer === "string" ? answer : JSON.stringify(answer));
};
connect(data);

if (asked.has("at")) history.replaceState(null, "", `../${asked.get("at")}${location.search}`);
const { tick } = await import("../page.js");
if (benchmark) {
  document.documentElement.dataset.reached = "loaded";
  const { measure } = await import("./performance.js");
  await drawn();
  document.documentElement.dataset.reached = "drawn";
  // Only the clock samples should advance dashboard time. Otherwise its
  // 30-second redraw can replace the river in the middle of a slow search.
  const now = Date.now, start = now();
  Date.now = () => start;
  try {
    const faults = await measure(count, tick);
    report([...broken, ...faults]);
  } finally {
    Date.now = now;
  }
} else if (asked.has("check")) {
  await drawn();
  const faults = trip ? await walked(trip) : asked.has("press") ? await pressed(tick) : [...faultsOf(document.body), ...filled(document.body), ...pageFaults(), ...asked.get("state") === "healthy" ? calmFaults(document.body) : []];
  if (asked.get("state") === "healthy" && !asked.has("by")) {
    if (document.querySelector("#state h2")) faults.push("The healthy page has a redundant headline");
    if (document.getElementById("by").getClientRects().length || document.getElementById("bands").innerText !== "Queue empty")
      faults.push("An empty queue should show only its status above the branch");
  }
  if (asked.has("forced") && (!matchMedia("(forced-colors: active)").matches || !document.querySelector("#list :is(.spot, .share, .gauges .length i)")))
    faults.push("The forced colors example needs visible chart data");
  if (asked.get("state") === "manySessions") faults.push(...await checkHeartbeats());
  report([...broken, ...faults]);
}
