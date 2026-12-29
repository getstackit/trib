const $ = id => document.getElementById(id);

let opener, modal = null;

// Only the top sheet takes input. Keep the dropdown popover available above it.
export function sheet(next) {
  if (next === modal) return;
  const pane = $("pane"), events = $("events");
  if (next) opener = next === events ? $("panel") : document.activeElement;
  if (modal) {
    modal.removeAttribute("role");
    modal.removeAttribute("aria-modal");
    if (modal === pane) pane.removeAttribute("aria-labelledby");
  }
  if ((next === pane) !== pane.classList.contains("sheet")) {
    pane.classList.toggle("sheet", next === pane);
    (next === pane ? pane : $("work")).append(events);
    (next === pane ? $("tools") : $("state")).after($("dials"));
    $("dials").inert = false; // It may have been behind the Events overlay.
  }
  for (const n of document.querySelectorAll("body > [role=status], header, main > :not(#work), #work > *")) n.inert = Boolean(next && n !== next);
  modal = next;
  if (modal) {
    if (modal === pane) pane.setAttribute("aria-labelledby", "sheet-title");
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");
    $(modal === events ? "raise" : "close").focus({ preventScroll: true });
  } else {
    // What led here may have been drawn again since.
    const again = opener?.isConnected ? opener : [...document.querySelectorAll("[data-key]")].find(n => n.dataset.key === opener?.dataset.key);
    again?.focus({ preventScroll: true });
  }
}

export const raised = () => Boolean(modal);
