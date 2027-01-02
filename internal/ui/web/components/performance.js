// Open whole.html?benchmark=1000 to see the same measurements as the page
// check. Count element creation even when put discards an unchanged tree.
import { drawn } from "./drawn.js";
import { $, search } from "./taps/tools.js";

function sample(act) {
  const create = document.createElement, svg = document.createElementNS;
  let html = 0, vector = 0;
  try {
    document.createElement = function (...args) { html++; return create.apply(this, args); };
    document.createElementNS = function (...args) { vector++; return svg.apply(this, args); };
    const start = performance.now();
    act();
    // Include style and layout, even when drawing didn't need to read them.
    void document.body.offsetHeight;
    return { ms: performance.now() - start, html, vector };
  } finally {
    document.createElement = create;
    document.createElementNS = svg;
  }
}

// The same work each time, of the kind that a redraw is: making elements, and their layout.
// It takes about 7 ms on a machine that has nothing else to do.
const usual = 7;
function reference() {
  const list = document.createElement("ul"), start = performance.now();
  for (let i = 0; i < 1500; i++) list.append(Object.assign(document.createElement("li"), { textContent: "Row " + i }));
  document.body.append(list);
  void document.body.offsetHeight;
  const ms = performance.now() - start;
  list.remove();
  void document.body.offsetHeight;
  return ms;
}

function check(name, samples, { ms, html, vector }, faults) {
  const fastest = Math.min(...samples.map(s => s.ms));
  const peak = key => Math.max(...samples.map(s => s[key]));
  const result = { ms: +fastest.toFixed(2), html: peak("html"), vector: peak("vector") };
  for (const [key, limit] of Object.entries({ ms, html, vector })) {
    if (result[key] > limit) faults.push(name + " used " + result[key] + " " + key + " (budget " + limit + ")");
  }
  return result;
}

export async function measure(count, tick) {
  const faults = [], results = {}, clock = [], references = [];
  if ($("dots").querySelectorAll(".pip").length !== count) faults.push("Expected " + count + " dots");
  const moving = $("log").querySelector("[data-duration]"), before = moving?.textContent;
  const now = Date.now, start = now();
  try {
    for (let i = 1; i <= 15; i++) {
      Date.now = () => start + i * 1000;
      references.push(reference());
      clock.push(sample(tick));
      if (i % 5 === 0) {
        document.documentElement.dataset.reached = "clock " + i;
        await new Promise(requestAnimationFrame);
      }
    }
  } finally {
    Date.now = now;
  }
  if (!moving?.isConnected || moving.textContent === before) faults.push("The stage clock must advance in place");
  // Other checks on the same worker make single samples slow, so the fastest one counts. If even
  // the fixed work is slow, the machine is, and the time allowed grows with it.
  const slower = Math.max(1, Math.min(...references) / usual);
  results.slower = +slower.toFixed(1);
  const budget = ms => +(ms * slower).toFixed(1);
  // The element limits apply to every sample, independent of queue length.
  results.clock = check("Clock", clock, { ms: budget(20), html: 30, vector: 0 }, faults);

  // Let browser_test.go time out a stalled step even when the whole benchmark
  // takes longer. Report progress between samples, outside the timed work.
  let step = 0;
  async function nextStep() {
    await drawn();
    document.documentElement.dataset.reached = ++step;
  }

  // Entering search can change the layout. Refinements keep it, even
  // when half the dots and stack connections change their highlight.
  search("item/");
  await nextStep();
  const broad = [], narrow = [], first = $("dots").querySelector(".tie");
  for (let i = 0; i < 5; i++) {
    narrow.push(sample(() => search("item/ blue")));
    if (!i && $("dots").getAnimations({ subtree: true }).some(a => a.transitionProperty === "opacity"))
      faults.push("Search highlights should update without fading");
    if ($("list").firstElementChild.textContent !== count / 2 + " matches" ||
        $("dots").querySelectorAll(".pip:not(.dim)").length !== count / 2) faults.push("Narrow search missed work");
    await nextStep();
    broad.push(sample(() => search("item/")));
    if ($("list").firstElementChild.textContent !== count - 1 + " matches" ||
        $("dots").querySelectorAll(".pip.dim").length !== 1) faults.push("Broad search missed work");
    await nextStep();
  }
  if (!first?.isConnected) faults.push("A search refinement replaced the river");
  const limits = { ms: budget(35 + count * .05), html: 360, vector: 64 };
  results.broad = check("Broad search", broad, limits, faults);
  results.narrow = check("Narrow search", narrow, limits, faults);

  // A row beyond the first screen must still open, fold and release its nodes.
  const key = '[data-key="rest found line"]';
  const fold = () => $("list").querySelector(key + " > summary");
  const hidden = () => $("list").querySelector(key + " .piece");
  if (hidden() || !fold()) faults.push("Search should defer the rest of the list");
  else {
    fold().click();
    await nextStep();
    if (!hidden()) faults.push("Show more did not draw the remaining work");
    fold().click();
    await nextStep();
    if (hidden()) faults.push("Folding the list kept the hidden work");
  }
  search("");
  await nextStep();
  results.elements = document.querySelectorAll("*").length;
  if (results.elements > 1100 + 6 * count) faults.push("Too many elements after clearing search: " + results.elements);

  // ArrowLeft selects the last draft. It starts inside a folded list.
  const drafts = $("bands").querySelector('[data-show="drafts"]');
  drafts.focus();
  const press = key => drafts.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
  press("ArrowLeft");
  press("Enter");
  await nextStep();
  const picked = $("list").querySelector('details[open][data-key="rest drafts"] .piece[open]');
  const name = "item/" + (count - 5);
  if (picked?.dataset.key !== "piece " + name || new URL(location).searchParams.get("work") !== name)
    faults.push("Keyboard navigation did not reveal and link the last draft");
  $("close").click();
  await nextStep();
  const output = document.createElement("pre");
  output.id = "measurements";
  output.textContent = JSON.stringify({ count, ...results }, null, 2);
  document.body.prepend(output);
  return faults;
}
