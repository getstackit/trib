// Open whole.html?benchmark=1000 to see the same measurements as the page
// check. Count element creation even when put discards an unchanged tree.
import { $ } from "./taps/tools.js";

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
    }
  } finally {
    Date.now = now;
  }
  if (!moving?.isConnected || moving.textContent === before) faults.push("The stage clock must advance in place");
  // Other checks on the same worker make single samples slow, so the fastest one counts. If even
  // the fixed work is slow, the machine is, and the time allowed grows with it.
  const slower = Math.max(1, Math.min(...references) / usual);
  results.slower = +slower.toFixed(1);
  // The element limits apply to every tick, independent of queue length.
  results.clock = check("Clock", clock, { ms: +(20 * slower).toFixed(1), html: 30, vector: 0 }, faults);
  const output = document.createElement("pre");
  output.id = "measurements";
  output.textContent = JSON.stringify({ count, ...results }, null, 2);
  document.body.prepend(output);
  return faults;
}
