// Promoting, and what was released before.
import { $, sheet, text } from "./tools.js";

const drawn = () => $("code").open && Boolean($("code").querySelector(".file[open] diffs-container"));

export const phone = [
  ["the line about promoting", "#offers .line", () => sheet() && text($("list")).includes("to production")],
  ["All releases", "#list [data-show^=releases]", () => sheet() && text($("list")).includes("Releases to production")],
  ["one release", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code", "#list .piece[open] > [data-code]", drawn],
  ["Close", "#code .above .fold:last-child", () => !$("code").open && sheet()],
  ["Close", "#close", () => !sheet()],
];

// Hold the first reply while somebody switches to another version.
let finish, fetchBefore;
function hold() {
  fetchBefore = globalThis.fetch;
  globalThis.fetch = async (path, options) => {
    if (options?.method === "POST") return new Promise(resolve => { finish = resolve; });
    const reply = await fetchBefore(path, options);
    if (!String(path).includes("manifest.json")) return reply;
    const m = await reply.json();
    return Response.json({ ...m, to: m.choices[1] });
  };
  $("list").querySelector("[data-act=yes]").click();
}

export const wide = [
  ["Environments", "#sections [data-show=environments]", () => Boolean($("list").querySelector(".environment"))],
  ["Releases", "#list .environment [data-show='releases production']", () => text($("list")).includes("Releases to production")],
  ["one release", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code", "#list .piece[open] > [data-code]", drawn],
  ["one column or two", "#code .sides", () => text($("code").querySelector(".sides")) === "One column" && drawn()],
  ["back", () => history.back(), () => !$("code").open && Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code again", "#list .piece[open] > [data-code]", drawn],
  ["Close", "#code .above .fold:last-child", () => !$("code").open && !location.search.includes("code=")],
  ["Close", "#close", () => !text($("list")).includes("Releases to production")],
  ["Other versions", "#offers [data-promote]", () => text($("list")).includes("to production")],
  ["Confirm", "#list [data-act=sure]", () => Boolean(document.querySelector("[data-act=yes]"))],
  ["Send", hold, () => finish && text($("list")).includes("Sending")],
  ["Another version", () => {
    $("choice").selectedIndex = 1;
    $("choice").dispatchEvent(new Event("change", { bubbles: true }));
  }, () => $("choice")?.selectedIndex === 1 && Boolean(document.querySelector("[data-act=sure]"))],
  ["The first reply leaves this review alone", () => {
    globalThis.fetch = fetchBefore;
    finish(new Response("ok"));
  }, () => Boolean(document.querySelector("[data-act=sure]")) && !text($("list")).includes("Asked trib watch")],
  ["Close", "#close", () => !text($("list")).includes("to production")],
];
