// Shows who signed in, at the end of the header, with a menu for signing out.

import { below, closeOnMove } from "./pop.js";

// showAccount puts somebody's name in a header, or takes it out if nobody signed in.
export function showAccount(header, name) {
  const button = header.querySelector("#person"), menu = header.querySelector("#account");
  button.hidden = !name;
  if (!name) return;
  button.setAttribute("aria-label", `Your account, ${name}`);
  button.querySelector(".face").textContent = [...name][0].toUpperCase();
  for (const n of header.querySelectorAll(".name")) n.textContent = name;
  // The menu is above everything else on the page, so nothing places it by itself.
  menu.addEventListener("toggle", () => { if (menu.matches(":popover-open")) below(menu, button); });
  closeOnMove(menu);
}

// signIn has somebody sign in and come back to what they look at. A guest asks for that. If
// somebody's sign-in ended, the page itself asks and says why.
export function signIn() {
  if (document.documentElement.dataset.guest === undefined) location.reload();
  else location.assign(`/sign-in?to=${encodeURIComponent(location.pathname + location.search)}`);
}
