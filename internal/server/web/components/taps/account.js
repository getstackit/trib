// Who signed in, at the end of the header.
import { $ } from "./tools.js";

const open = () => $("account").matches(":popover-open");

export const everywhere = [
  ["Your account", "#person", () => open() && $("account").getBoundingClientRect().right <= innerWidth && $("sign-out").getBoundingClientRect().top >= $("person").getBoundingClientRect().bottom],
  ["Close your account", "#person", () => !open()],
  ...new URLSearchParams(location.search).has("hosted") ? [
    ["room for the project name", () => { $("project").selectedIndex = 1; }, () => $("project").offsetWidth >= 90 && $("sections").scrollWidth <= $("sections").clientWidth && document.documentElement.scrollWidth <= innerWidth],
  ] : [],
];
