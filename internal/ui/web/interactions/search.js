import { icon } from "../parts/icon.js";
import { across, eventMatches, matchesIn } from "../search.js";
import { el } from "../words.js";

export function searchField(box) {
  const begin = el("button"), input = el("input"), end = el("button", "fold", "Close");
  const count = el("span"), list = el("div", "pop");
  begin.id = "begin-search";
  end.id = "end-search";
  begin.type = end.type = "button";
  count.id = "result-count";
  count.setAttribute("role", "status");
  input.id = "find";
  input.type = "search";
  input.autocomplete = "off";
  input.placeholder = "Search or jump to…";
  for (const n of [input, begin]) {
    n.setAttribute("aria-label", "Search projects, pages, work and events");
    n.setAttribute("aria-keyshortcuts", "/ Control+k Meta+k");
  }
  input.setAttribute("role", "combobox");
  input.setAttribute("aria-autocomplete", "list");
  input.setAttribute("aria-expanded", "false");
  list.id = "suggestions";
  list.hidden = true;
  list.setAttribute("role", "listbox");
  list.setAttribute("aria-label", "Search results");
  input.setAttribute("aria-controls", list.id);
  box.append(icon("search"), begin, input, end, count, list);

  return { begin, input, list };
}

// The input keeps focus while the active option moves, so typing always refines the search.
export function searchBox({ projects, current, visit, submit, beforeOpen }) {
  const box = document.getElementById("browse");
  const { begin, input, list } = searchField(box);
  const snapshots = new Map();
  let items = [], active = -1, moved = false, remote = [], loading = false, failed = false, timer, request;
  function select(index) {
    list.querySelector('[aria-selected="true"]')?.setAttribute("aria-selected", "false");
    active = index;
    const row = list.querySelector(`#suggestion-${index}`);
    if (!row) return input.removeAttribute("aria-activedescendant");
    row.setAttribute("aria-selected", "true");
    input.setAttribute("aria-activedescendant", row.id);
    row.scrollIntoView({ block: "nearest" });
  }

  function draw() {
    if (document.activeElement !== input) return;
    const text = input.value.trim(), query = text.toLowerCase();
    const here = current?.(text);
    const local = here ? [...matchesIn(here.name, here.base, here.page, text), ...eventMatches(here.name, here.base, here.events)] : [];
    const links = projects().filter(p => p.name.toLowerCase().includes(query))
      .map(p => ({ group: "Projects", label: p.name, href: p.base.href, icon: "river" }));
    const previous = moved && items[active]?.href;
    items = [];
    const nodes = [];
    function group(title, rows) {
      if (!rows.length) return;
      if (title) nodes.push(el("b", "", title));
      for (const item of rows) {
        const row = el("a", "", icon(item.icon), el("span", "", item.label), item.name ? el("small", "", item.name) : null);
        row.id = "suggestion-" + items.length;
        row.href = item.href;
        row.tabIndex = -1;
        row.setAttribute("role", "option");
        row.setAttribute("aria-selected", "false");
        row.addEventListener("mousedown", e => e.preventDefault());
        row.addEventListener("click", e => {
          if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
          if (!item.local) return;
          e.preventDefault();
          if (item.show) {
            input.blur();
            visit(item);
          } else submit();
        });
        items.push(item);
        nodes.push(row);
      }
    }
    const score = item => item.label.toLowerCase() === query ? 0 : item.label.toLowerCase().startsWith(query) ? 1 : 2;
    group("Projects", links.sort((a, b) => score(a) - score(b)));
    for (const title of ["Pages", "Work", "Commits", "Events"]) {
      if (title === "Work" && here && text) {
        const url = new URL(location.href);
        url.searchParams.set("find", text);
        group("", [{ label: "Search for “" + text + "”", icon: "search", name: here.name, href: url.href, local: true }]);
      }
      const rows = [...local.filter(r => r.group === title).map(r => ({ ...r, local: Boolean(r.show) })), ...remote.filter(r => r.group === title)];
      group(title, rows);
    }
    if (loading) nodes.push(el("p", "detail", "Searching projects…"));
    else if (failed) nodes.push(el("p", "detail", "Some projects couldn’t be searched."));
    else if (!items.length) nodes.push(el("p", "detail", "No matches"));
    list.replaceChildren(...nodes);
    list.hidden = false;
    input.setAttribute("aria-expanded", "true");
    const keep = items.findIndex(r => r.href === previous);
    select(keep < 0 && text && items.length ? 0 : keep);
  }

  function stop() {
    clearTimeout(timer);
    request?.abort();
    remote = [];
    loading = failed = false;
  }

  function refresh() {
    stop();
    if (document.activeElement !== input) return;
    items = [];
    moved = false;
    list.scrollTop = 0;
    const text = input.value.trim(), others = projects().filter(p => !p.home);
    if (text && others.length) {
      loading = true;
      timer = setTimeout(async () => {
        request = new AbortController();
        const { signal } = request;
        await across(others, text, signal, (rows, error) => {
          remote.push(...rows);
          failed ||= error;
          draw();
        }, snapshots);
        if (!signal.aborted) { loading = false; draw(); }
      }, 250);
    }
    draw();
  }

  input.addEventListener("focus", () => { box.classList.add("editing"); refresh(); });
  input.addEventListener("input", refresh);
  input.addEventListener("blur", () => {
    stop();
    snapshots.clear();
    list.hidden = true;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
  });
  input.addEventListener("keydown", e => {
    if (e.isComposing || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    if (["ArrowDown", "ArrowUp"].includes(e.key) && items.length) {
      e.preventDefault();
      moved = true;
      select(e.key === "ArrowDown" ? (active + 1) % items.length : active <= 0 ? items.length - 1 : active - 1);
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (active >= 0) list.querySelector(`#suggestion-${active}`).click();
      else if (input.value.trim()) submit?.();
    }
  });
  begin.addEventListener("click", () => {
    beforeOpen?.();
    box.classList.add("editing");
    input.focus();
    input.select();
  });
  box.addEventListener("focusout", e => {
    if (!box.contains(e.relatedTarget)) box.classList.remove("editing");
  });
  document.addEventListener("keydown", e => {
    if (e.defaultPrevented || e.isComposing || e.altKey || e.shiftKey || !(e.ctrlKey || e.metaKey) || e.key !== "k") return;
    if (e.target.isContentEditable || e.target.matches("input:not(#find), select, textarea") || document.querySelector("dialog[open], :popover-open, #events[aria-modal]")) return;
    e.preventDefault();
    begin.click();
  });
  return { refresh, draw };
}
