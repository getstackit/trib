// Muting a test, and changing one's mind about it.
import { update } from "../live.js";
import { more } from "./sections.js";
import { $, text } from "./tools.js";

const flaky = "#list [data-key^='test test TestWork']", list = () => text($("list")), typed = () => document.querySelector("#list .typed");

export const everywhere = [
  ...more,
  ["Tests", "header [data-key='section Tests']", () => list().includes("Fail at random")],
  ["a test", `${flaky} > summary`, () => Boolean(document.querySelector(`${flaky}[open]`))],
  ["Mute for 7 days", `${flaky} [data-do=why]`, () => document.activeElement === typed()],
  ["Not now", `${flaky} [data-do=no]`, () => !typed()],
  ["Mute for 7 days again", `${flaky} [data-do=why]`, () => document.activeElement === typed()],
  ["why, while the page draws again", () => { typed().value = "mended soon"; document.dispatchEvent(new Event("visibilitychange")); }, () => typed()?.value === "mended soon" && document.activeElement === typed()],
  ["a live update keeps the reason and selection", () => {
    typed().setSelectionRange(2, 7);
    // Force replacement of the focused input when the new status arrives.
    $("list").append(document.createElement("br"));
    update({ repo: "shop-updated" });
  }, () => text($("repo")) === "shop-updated" && !$("list").lastElementChild.matches("br")
    && document.activeElement === typed() && typed().value === "mended soon" && typed().selectionStart === 2 && typed().selectionEnd === 7],
  ["Mute it", `${flaky} [type=submit]`, () => list().includes("Asked trib watch to do it.")],
  ["Close", "#close", () => !list().includes("Fail at random")],
  ["Restore the project name", () => update({ repo: "shop" }), () => text($("repo")) === "shop"],
];
