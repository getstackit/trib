// Shows the first page of trib host with made-up projects, such as projects.html?state=busy, as
// whole.js does for the page of one. It needs the host's own files, so only trib host can show it.
import { clashes, sheetsAt } from "./clashes.js";
import { faultsOf, filled, report } from "./design.js";
import { Answer, drawn } from "./drawn.js";
import { journey, walked } from "./journeys.js";
import { states } from "./samples.js";

const asked = new URLSearchParams(location.search), broken = [];
addEventListener("error", e => broken.push(`Broken: ${e.message}`));
addEventListener("unhandledrejection", e => broken.push(`Broken: ${e.reason}`));

const sheets = { ...await sheetsAt(new URL("../", import.meta.url)), "host.css": await (await fetch("../../host.css")).text() };
const page = new DOMParser().parseFromString(await (await fetch("../../")).text(), "text/html");
document.body.replaceChildren(...page.body.childNodes);
document.documentElement.style.colorScheme = asked.get("theme") ?? "";

const project = (name, more) => ({ name, url: `https://forge.example/shop/${name}.git`, landing: true, work: { path: `p/${name}`, password: "made-up" }, ...more });
const moments = {
  quiet: [[project("shop"), project("stock")], states.healthy, states.proven],
  busy: [[project("shop"), project("stock")], states.busy, states.healthy],
  broken: [[project("shop"), project("stock"), project("mail", { work: { automatic: true }, landing: false, problem: "can’t read the repository" }), project("new", { landing: false, problem: "starting" })], states.busy, states.broken],
};
const trip = await journey(asked);
const [projects, shop, stock] = moments[trip?.state ?? asked.get("state")] ?? moments.broken;
const answers = {
  "projects.json": projects,
  "update.json": { current: "0.5.0", latest: "0.6.0", notes: "https://example.org/releases", guide: "https://example.org/upgrade", can_apply: true },
  "p/shop/status.json": shop(),
  "p/stock/status.json": stock(),
  "connections.json": { can: true, connections: [
    { id: "one", name: "shop", manage: "https://forge.example/apps/one", repositories: [{ name: "shop/returns", url: "https://forge.example/shop/returns.git" }] },
    { id: "two", name: "ann", manage: "https://forge.example/apps/two", repositories: [] }] },
};
globalThis.fetch = async path => path in answers ? new Answer(JSON.stringify(answers[path])) : new Answer("not here", { status: 404 });

for (const image of document.images) image.src = new URL(`../../${image.getAttribute("src")}`, import.meta.url);
await import("../../host.js");
if (asked.has("check") && trip) {
  await drawn();
  report([...broken, ...await walked(trip)]);
} else if (asked.has("check")) {
  await drawn();
  if (!document.querySelector("#update button")?.textContent.includes("0.6.0")) broken.push("Missing the update for both services");
  if (!document.querySelectorAll("#projects > li").length) broken.push("Broken: it lists no projects");
  if (asked.get("state") === "busy" && document.querySelector("#needed .by > :first-child")?.textContent !== "Blocks 2 others")
    broken.push("The review should lead with the work it blocks");
  for (const more of document.querySelectorAll("#projects details")) more.open = true;
  report([...broken, ...faultsOf(document.body), ...filled(document.body), ...clashes(sheets, { only: "host.css" })]);
}
