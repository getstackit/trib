// The dials, and what is behind one.
import { $, explained, sheet, text } from "./tools.js";

export const phone = [
  ["All measures", "#sections [data-key='section Speed']", () => sheet() && $("dials").querySelectorAll(".dial").length === 5],
  ["a dial", ".dials li:nth-child(2) .dial", () => sheet() && Boolean($("list").querySelector(".chart .spot"))],
  ["View data", "#list .readings summary", () => {
    const data = $("list").querySelector(".readings[open]");
    return data && data.querySelectorAll("tr").length === data.parentElement.querySelectorAll(".spot").length;
  }],
  ["Same dial keeps the data open", ".dial[aria-current]", () => Boolean($("list").querySelector(".readings[open]"))],
  ["Another dial in the sheet", ".dial[data-show='dial checks']", () => sheet() && text($("list")).includes("After landing")],
  ["Back to the readings", () => history.back(), () => Boolean($("list").querySelector(".readings[open]"))],
  ["Close", "#close", () => !sheet() && document.activeElement.dataset.key === "section Speed"],
];

export const wide = [
  ["Only what is off is on the front page", () => {}, () => !$("dials").querySelector(".dial")],
  ["Speed", "#sections [data-key='section Speed']", () => $("dials").querySelectorAll(".dial").length === 5],
  ["pointing at a dial", () => $("dials").querySelector("li:nth-child(5) .name").dispatchEvent(new PointerEvent("pointerover", { bubbles: true, pointerType: "mouse" })), () => explained("commit passed")],
  ["Escape", () => dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" })), () => $("explain").hidden],
  ["touching a dial", () => $("dials").querySelector(".name").dispatchEvent(new PointerEvent("pointerover", { bubbles: true, pointerType: "touch" })), () => $("explain").hidden],
  ["a dial", ".dials li:nth-child(3) .dial", () => Boolean($("list").querySelector(".strip"))],
  ["the newest version", ".dials li:nth-child(5) .dial", () => text($("list")).includes("What a new version waits for")],
  ["how long its checks take", "#list [data-show='dial checks']", () => text($("list")).includes("After landing")],
  ["the same dial again", ".dials li:nth-child(3) .dial", () => location.pathname === "/dials/checks" && Boolean($("list").querySelector(".strip"))],
  ["Speed keeps the selected dial", "#sections [data-key='section Speed']", () => location.pathname === "/dials/checks"],
  ["Back once returns to the previous dial", () => history.back(), () => text($("list")).includes("What a new version waits for")],
  ["Back to River", "#close", () => !$("dials").querySelector(".dial")],
];
