import { el } from "../words.js";

// Use real focus so Enter, Tab and the browser's link shortcuts still work.
export function move(e, selector) {
  const down = e.key === "j" || e.key === "ArrowDown";
  const rows = [...document.querySelectorAll(selector)];
  const at = rows.indexOf(e.target);
  if (at < 0 && e.key.startsWith("Arrow")) return;
  const step = down ? 1 : -1;
  const start = at < 0 && !down ? rows.length : at;
  for (let i = start + step; rows[i]; i += step) {
    if (rows[i].disabled || !rows[i].checkVisibility() || rows[i].closest("[inert]")) continue;
    e.preventDefault();
    rows[i].focus();
    return;
  }
}

export function shortcuts(guide, act) {
  const button = document.getElementById("shortcuts");
  const enabled = el("input");
  enabled.type = "checkbox";
  enabled.checked = localStorage.getItem("shortcuts") !== "off";
  enabled.addEventListener("change", () => localStorage.setItem("shortcuts", enabled.checked ? "on" : "off"));
  const close = el("button", "fold", "Close");
  const list = el("dl");
  const dialog = el("dialog", "pop shortcuts", el("div", "", el("h2", "", "Keyboard shortcuts"), close),
    list, el("label", "", enabled, "Use single-key shortcuts"));
  dialog.setAttribute("aria-label", "Keyboard shortcuts");
  document.body.append(dialog);
  close.addEventListener("click", () => dialog.close());
  button.addEventListener("click", () => {
    list.replaceChildren(...[...guide(), ["Enter", "Open selection"], ["Tab", "Next control"], ["Esc", "Close"], ["?", "Keyboard shortcuts"]]
      .flatMap(([keys, action]) => [el("dt", "", keys.split(" ").map(key => el("kbd", "", key))), el("dd", "", action)]));
    dialog.showModal();
  });
  document.addEventListener("keydown", e => {
    if (e.defaultPrevented || e.isComposing || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey && e.key !== "?") return;
    if (dialog.open && e.key === "?") {
      e.preventDefault();
      if (!e.repeat) dialog.close();
      return;
    }
    if (document.querySelector(":popover-open, dialog[open]")) return;
    if (e.target.isContentEditable || e.target.matches("textarea, input:not(#find)")) return;
    if (e.key !== "Escape" && e.target.matches("select, input")) return;
    if (e.key.length === 1 && !enabled.checked) return;
    if (e.key === "?") {
      e.preventDefault();
      if (!e.repeat) button.click();
    } else act(e);
  });
}
