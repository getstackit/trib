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

function check(name, samples, { ms, html, vector }, faults) {
  const median = samples.map(s => s.ms).sort((a, b) => a - b)[Math.floor(samples.length / 2)];
  const peak = key => Math.max(...samples.map(s => s[key]));
  const result = { ms: +median.toFixed(2), html: peak("html"), vector: peak("vector") };
  for (const [key, limit] of Object.entries({ ms, html, vector })) {
    if (result[key] > limit) faults.push(name + " used " + result[key] + " " + key + " (budget " + limit + ")");
  }
  return result;
}

export async function measure(count, tick) {
  const faults = [], results = {}, clock = [];
  if ($("dots").querySelectorAll(".pip").length !== count) faults.push("Expected " + count + " dots");
  const moving = $("log").querySelector("[data-duration]"), before = moving?.textContent;
  const now = Date.now, start = now();
  try {
    for (let i = 1; i <= 5; i++) {
      Date.now = () => start + i * 3000;
      clock.push(sample(tick));
    }
  } finally {
    Date.now = now;
  }
  if (!moving?.isConnected || moving.textContent === before) faults.push("The stage clock must advance in place");
  // Use the median for time to tolerate a slow frame on a shared worker.
  // The element limits apply to every tick, independent of queue length.
  results.clock = check("Clock", clock, { ms: 20, html: 30, vector: 0 }, faults);
  const output = document.createElement("pre");
  output.id = "measurements";
  output.textContent = JSON.stringify({ count, ...results }, null, 2);
  document.body.prepend(output);
  return faults;
}
