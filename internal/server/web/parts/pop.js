// What opens above the page: menus, and the lists of dropdowns. pop.css has how they look.
import { el } from "../words.js";
import { icon } from "./icon.js";

const gap = 6, rim = 8, placed = new WeakMap();

// below puts an open box at a button, inside the window. It is above the button if there is no
// room below it, and ends where the button ends if that is at the right.
export function below(box, button) {
  const at = button.getBoundingClientRect(), { clientWidth: wide, clientHeight: high } = document.documentElement;
  placed.set(box, { button, top: at.top });
  box.style.maxHeight = "";
  const down = high - at.bottom - gap - rim, up = at.top - gap - rim, above = box.offsetHeight > down && up > down;
  box.style.maxHeight = `${Math.max(120, above ? up : down)}px`;
  const left = at.left + at.width / 2 > wide / 2 ? at.right - box.offsetWidth : at.left;
  box.style.left = `${Math.max(rim, Math.min(left, wide - rim - box.offsetWidth))}px`;
  box.style.top = `${above ? at.top - gap - box.offsetHeight : at.bottom + gap}px`;
}

const isOpen = box => box.matches(":popover-open");

// closeOnMove closes a box when its button is no longer where it was.
export function closeOnMove(box) {
  const moved = () => { const { button, top } = placed.get(box) ?? {}; return button && Math.abs(button.getBoundingClientRect().top - top) > 1; };
  addEventListener("scroll", () => { if (isOpen(box) && moved()) box.hidePopover(); }, { passive: true });
  addEventListener("resize", () => { if (isOpen(box)) box.hidePopover(); });
}

// dropdowns lets every select on the page open a list that looks like the rest of it. The select
// itself stays, with its value, its name for screen readers and its "change". A finger gets the
// list of the phone, which is made for that.
//
// An option can say in data-name what it is called in the list, where the select's label is above it.
export function dropdowns() {
  const list = el("div", "pop options");
  list.id = "choices";
  list.popover = "auto";
  list.setAttribute("role", "listbox");
  document.body.append(list);
  closeOnMove(list);
  let select, touched = false, wasOpen = false;
  // Only somebody at the keyboard needs a ring around where they are.
  const byKeys = is => list.classList.toggle("keys", is);

  const rowOf = option => {
    const row = el("button", "", el("span", "", option.dataset.name ?? option.text), option.selected ? icon("passed") : null);
    row.type = "button";
    row.value = option.value;
    row.setAttribute("role", "option");
    row.setAttribute("aria-selected", option.selected);
    return row;
  };
  const rows = () => [...list.querySelectorAll("button")];

  function open(from) {
    select = from;
    const named = [...select.options].some(o => o.dataset.name), label = select.getAttribute("aria-label");
    list.setAttribute("aria-label", label);
    list.replaceChildren(...named ? [el("b", "", label)] : [], ...[...select.children].flatMap(n =>
      n.matches("optgroup") ? [el("b", "", n.label), ...[...n.children].map(rowOf)] : rowOf(n)));
    list.style.minWidth = `${select.offsetWidth}px`;
    list.style.maxWidth = named ? "" : `${Math.max(select.offsetWidth, 280)}px`;
    list.showPopover();
    below(list, select);
    const chosen = list.querySelector("[aria-selected=true]") ?? rows()[0];
    chosen?.focus({ preventScroll: true });
    if (chosen) list.scrollTop = chosen.offsetTop - list.clientHeight / 2;
  }

  const selectAt = e => e.target.closest?.("select");
  // The browser's own list opens with the press, and ours with the click that follows.
  addEventListener("pointerdown", e => { touched = e.pointerType === "touch"; wasOpen = isOpen(list) && selectAt(e) === select; }, { capture: true });
  addEventListener("mousedown", e => {
    if (touched || e.button || !selectAt(e)) return;
    e.preventDefault();
  });
  addEventListener("click", e => {
    if (!touched && selectAt(e) && !wasOpen) { byKeys(false); open(selectAt(e)); }
    wasOpen = false;
  });
  addEventListener("keydown", e => {
    if (!selectAt(e) || ![" ", "ArrowDown", "ArrowUp"].includes(e.key)) return;
    e.preventDefault();
    byKeys(true);
    open(selectAt(e));
  });

  list.addEventListener("click", e => {
    const row = e.target.closest("button");
    if (!row) return;
    // The page may have drawn the select again meanwhile.
    const now = select.isConnected ? select : document.getElementById(select.id);
    list.hidePopover();
    if (list.matches(".keys")) now?.focus({ preventScroll: true });
    if (!now || now.value === row.value) return;
    now.value = row.value;
    now.dispatchEvent(new Event("change", { bubbles: true }));
  });
  list.addEventListener("keydown", e => {
    const all = rows(), at = all.indexOf(document.activeElement);
    const to = { ArrowDown: Math.min(at + 1, all.length - 1), ArrowUp: Math.max(at - 1, 0), Home: 0, End: all.length - 1 }[e.key]
      ?? (/^\S$/.test(e.key) && !e.metaKey && !e.ctrlKey ? [...all.keys()].map(i => (at + 1 + i) % all.length).find(i => all[i].textContent.toLowerCase().startsWith(e.key.toLowerCase())) : null);
    // The page has keys of its own, which aren't for somebody who is in a list.
    e.stopPropagation();
    if (e.key === "Escape") {
      e.preventDefault();
      list.hidePopover();
      select.focus({ preventScroll: true });
      return;
    }
    if (e.key === "Tab") list.hidePopover();
    if (to == null) return;
    e.preventDefault();
    byKeys(true);
    all[to].focus();
  });
}
