// Promoting, and what was released before.
import { maxPromotionAnswerBytes } from "../../names.js";
import { short } from "../samples.js";
import { $, sheet, text } from "./tools.js";

const drawn = () => $("code").open && Boolean($("code").querySelector(".file[open] diffs-container"));

const fileFocus = ["focus stays inside the file", () => $("code").querySelector(".file > summary").focus(), () => {
  const file = document.activeElement;
  return file.matches(".file > summary") && parseFloat(getComputedStyle(file).outlineOffset) <= -parseFloat(getComputedStyle(file).getPropertyValue("--ring"));
}];

export const phone = [
  ["Releases", "#sections [data-show=environments]", () => sheet() && Boolean($("list").querySelector(".environment"))],
  ["All releases", "#list [data-show^=releases]", () => sheet() && text($("list")).includes("production history")],
  ["one release", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code", "#list .piece[open] > [data-code]", drawn],
  fileFocus,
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
    return Response.json(m);
  };
  $("list").querySelector("[data-do=yes]").click();
}

export const wide = [
  ["Releases", "#sections [data-show=environments]", () => Boolean($("list").querySelector(".environment"))],
  ["Production history", "#list .environment [data-show='releases production']", () => text($("list")).includes("production history")],
  ["one release", "#list .piece > summary", () => Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code", "#list .piece[open] > [data-code]", drawn],
  fileFocus,
  ["one column or two", "#code .sides", () => text($("code").querySelector(".sides")) === "One column" && drawn()],
  ["back", () => history.back(), () => !$("code").open && Boolean($("list").querySelector(".piece[open] .change"))],
  ["its code again", "#list .piece[open] > [data-code]", drawn],
  ["Close", "#code .above .fold:last-child", () => !$("code").open && !location.search.includes("code=")],
  ["Releases from release history", "#parent", () => Boolean($("list").querySelector(".environment"))],
  ["Back to River", "#close", () => !$("list").querySelector(".environment")],
  ["Releases, once more", "#sections [data-show=environments]", () => Boolean($("list").querySelector(".environment"))],
  ["Roll back", "#list [data-show='rollback production']", () => text($("list")).includes("Roll back production") && $("list").querySelectorAll("[data-promote]").length === 2],
  ["Review going back", "#list .go[data-promote]", () => text($("list")).includes("Takes away 2 changes") && text($("list").querySelector("[data-do=sure]")) === "Roll back production"],
  ["Another version to go back to", "#list [data-show='rollback production']", () => location.pathname === "/rollback/production" && $("list").querySelectorAll(".go").length === 2],
  ["Releases from rolling back", "#parent", () => Boolean($("list").querySelector(".environment"))],
  ["Back to River", "#close", () => !$("list").querySelector(".environment")],
];

// It starts from Releases.
export const release = [
  ["River", "#close", () => !$("list").querySelector(".environment")],
  ["Review release", "#list .go[data-promote]", () => text($("list")).includes("Review what goes to production")],
  ["Confirm", "#list [data-do=sure]", () => Boolean(document.querySelector("[data-do=yes]"))],
  ["Send", hold, () => finish && text($("list")).includes("Sending")],
  ["Other versions", "#list .others summary", () => Boolean($("list").querySelector(".others[open] [data-promote]"))],
  ["Another version", "#list .others [data-promote]", () => location.pathname.startsWith(`/promote/production/${short(3)}`) && Boolean(document.querySelector("[data-do=sure]"))],
  ["The first reply leaves this review alone", () => {
    globalThis.fetch = fetchBefore;
    finish(new Response("ok"));
  }, () => Boolean(document.querySelector("[data-do=sure]")) && !text($("list")).includes("Asked trib watch")],
];

let sent, draft;
const answer = name => $("list").querySelector(`input[name=${name}]`);
const errorFor = input => text($(input.getAttribute("aria-describedby")));
const atLimit = "🚀".repeat(Math.floor(maxPromotionAnswerBytes / 4)) + "x".repeat(maxPromotionAnswerBytes % 4);
const overLimit = atLimit + "🚀";
export const versioned = [
  ["Version fields", "#list [data-promote]", () => Boolean($("list").querySelector("input[name=release_train]"))],
  ["Missing answers", "#list form button", () => document.activeElement === answer("version") && errorFor(answer("version")) === "Enter an answer."],
  ["A refresh keeps the editor and its text while typing", () => {
    document.dispatchEvent(new Event("visibilitychange"));
    draft = answer("release_train");
    draft.focus();
    draft.value = "🚀 draft";
    draft.setSelectionRange(2, 2);
    draft.dispatchEvent(new Event("input"));
    document.dispatchEvent(new Event("visibilitychange"));
  }, () => document.activeElement === draft && draft.value === "🚀 draft" && draft.selectionStart === 2],
  ["An answer is too long in bytes", () => {
    answer("version").value = "0.3.0";
    const train = answer("release_train");
    train.value = overLimit;
    train.dispatchEvent(new Event("input"));
  }, () => answer("release_train").value === overLimit && errorFor(answer("release_train")).includes(`at most ${maxPromotionAnswerBytes} bytes`)],
  ["Long answers cannot be confirmed", "#list form button", () => document.activeElement === answer("release_train") && !$("list").querySelector("[data-do=yes]")],
  ["Control characters cannot be confirmed", () => {
    answer("release_train").value = "stable\u0085";
    $("list").querySelector("form").requestSubmit();
  }, () => errorFor(answer("release_train")).includes("Remove control characters") && !$("list").querySelector("[data-do=yes]")],
  ["An answer at the UTF-8 limit can be confirmed", () => {
    answer("release_train").value = atLimit;
    $("list").querySelector("form").requestSubmit();
  }, () => text(document.activeElement).includes("0.3.0") && text(document.activeElement).includes(atLimit)],
  ["Correct the release train", "#list [data-do=no]", () => answer("release_train")?.value === atLimit && !answer("release_train").hasAttribute("aria-invalid")],
  ["Enter answers", () => {
    answer("release_train").value = "stable";
    $("list").querySelector("form").requestSubmit();
  }, () => text(document.activeElement).includes("0.3.0") && text(document.activeElement).includes("stable")],
  ["Edit answers", "#list [data-do=no]", () => $("list").querySelector("input[name=release_train]")?.value === "stable"],
  ["Confirm answers", "#list form button", () => Boolean($("list").querySelector("[data-do=yes]"))],
  ["Send answers", () => {
    const before = globalThis.fetch;
    globalThis.fetch = async (path, options) => {
      if (options?.method !== "POST") return before(path, options);
      sent = JSON.parse(options.body);
      globalThis.fetch = before;
      return new Response("ok");
    };
    $("list").querySelector("[data-do=yes]").click();
  }, () => sent?.with?.version === "0.3.0" && sent.with.release_train === "stable" && sent.stage === "production"],
];
