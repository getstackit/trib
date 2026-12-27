// The one place that knows the library for diffs, https://diffs.com. The page only calls what is
// exported here.
import { FileDiff, getFiletypeFromFileName, i18n, parsePatchFiles } from "@pierre/diffs";
import { bundledLanguages } from "shiki/langs";

i18n.set({ messages: { unmodifiedLines: "{count, plural, one {# unchanged line} other {# unchanged lines}}", unknownUnmodifiedLines: "The rest of the file",
  loadingUnchangedLines: "Loading", failedToLoadUnchangedLines: "Can’t get the rest of the file" } });

// filesOf splits a diff by file. A name that isn't in the diff stays empty.
export const filesOf = diff => parsePatchFiles(diff).flatMap(p => p.files).map(f => {
  let added = 0, cut = 0;
  for (const h of f.hunks) {
    added += h.additionLines;
    cut += h.deletionLines;
  }
  const lang = getFiletypeFromFileName(f.name);
  return { name: f.name, was: f.prevName ?? "", type: f.type, added, cut, lines: f.unifiedLineCount, diff: { ...f, lang: Object.hasOwn(bundledLanguages, lang) ? lang : "text" } };
});

// styled does what the page's security header stops. That takes no styles from HTML, which is
// how the library writes them, but it does take them from a script. The build has them in
// data-style and in a template instead, and this sets them before each paint.
function styled(root) {
  const own = root.adoptedStyleSheets, sheet = new CSSStyleSheet();
  let from = "";
  const look = () => {
    const css = [...root.querySelectorAll("template")].map(n => n.textContent).join("\n");
    if (css !== from) sheet.replaceSync(from = css);
    root.adoptedStyleSheets = [...own, sheet];
  };
  const set = n => {
    n.style.cssText = n.dataset.style;
    n.removeAttribute("data-style");
  };
  const every = node => {
    if (node.nodeType !== Node.ELEMENT_NODE) return;
    if (node.hasAttribute("data-style")) set(node);
    node.querySelectorAll("[data-style]").forEach(set);
  };
  new MutationObserver(changes => {
    for (const c of changes) {
      if (c.type !== "attributes") c.addedNodes.forEach(every);
      else if (c.target.hasAttribute("data-style")) set(c.target);
    }
    look();
  }).observe(root, { childList: true, subtree: true, characterData: true, attributeFilter: ["data-style"] });
  [...root.children].forEach(every);
  look();
}

// show draws the diff of one file in a box. Load gets the whole file before and after, for whoever
// wants to see more of what is around a change. It returns what changes between one column and two.
export function show(box, file, { split, load }) {
  const options = { theme: { light: "pierre-light", dark: "pierre-dark" }, diffStyle: split ? "split" : "unified", disableFileHeader: true,
    hunkSeparators: "line-info", ...load ? { loadDiffFiles: () => load(file) } : {} };
  const drawn = new FileDiff(options);
  drawn.render({ fileDiff: file.diff, containerWrapper: box });
  styled(box.querySelector("diffs-container").shadowRoot);
  return { split(on) {
    drawn.setOptions({ ...drawn.options, diffStyle: on ? "split" : "unified" });
    drawn.rerender();
  } };
}
