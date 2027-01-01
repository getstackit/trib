import { day, el, length, plural } from "./words.js";
import { dot, line } from "./parts/line.js";
import { measure, small, strip } from "./parts/chart.js";

const ms = n => length((n ?? 0) / 1000);
const size = n => n >= 2 ** 30 ? `${(n / 2 ** 30).toFixed(1)} GiB` : n >= 2 ** 20 ? `${(n / 2 ** 20).toFixed(1)} MiB` : n >= 1024 ? `${Math.round(n / 1024)} KiB` : `${n} B`;
const pack = b => b.pack === "go" ? "Go" : b.pack === "node" ? "Node.js" : b.pack ?? "Custom build";
const cache = b => b.pack && !b.build_ms;
const hit = b => b.result === "hit";
const percent = n => `${Math.round(100 * n)}%`;
const reasons = { cold: "no matching output", busy: "wait expired", invalid: "invalid output", unavailable: "Depot unavailable", existing: "output already present", output: "unsuitable output", upload: "upload failed", build: "" };

export function summarize(builds) {
  const hits = builds.filter(hit), fallback = builds.filter(b => b.result === "fallback").length;
  const timed = hits.filter(b => b.build_ms > 0);
  return { hits: hits.length, rate: percent(hits.length / builds.length), fallback,
    together: hits.filter(b => b.waited).length,
    avoided: timed.length ? timed.reduce((sum, b) => sum + b.build_ms, 0) : null,
    bytes: hits.reduce((sum, b) => sum + (b.bytes ?? 0) + (b.reused_bytes ?? 0), 0),
    reused: hits.reduce((sum, b) => sum + (b.reused_bytes ?? 0), 0),
    sent: builds.reduce((sum, b) => sum + (b.sent_bytes ?? 0), 0) };
}

export function detail(b) {
  if (cache(b)) {
    if (hit(b) && b.local) return `${pack(b)} cache reused on this worker`;
    if (hit(b) && b.previous) return `${pack(b)} cache from a previous commit restored in ${ms(b.lookup_ms)}`;
    if (hit(b)) return `${pack(b)} cache restored in ${ms(b.lookup_ms)}`;
    return [`${pack(b)} cache`, b.reason === "cold" ? "cold" : reasons[b.reason]].filter(Boolean).join(" · ");
  }
  if (hit(b)) return `${b.waited ? "Waited and restored" : "Restored"} in ${ms(b.lookup_ms)}`;
  return [b.reason === "build" ? "Local build failed" : "Built locally", reasons[b.reason]].filter(Boolean).join(" · ");
}

export function overview(checks) {
  if (!checks?.length) return null;
  const all = checks.flatMap(c => c.builds), s = summarize(all);
  const link = el("button", "fold", "Depot");
  link.type = "button";
  link.dataset.show = link.dataset.key = "depot";
  return el("p", "detail", link, ` · ${plural(s.hits, "hit")} in ${plural(all.length, "lookup")} · ${s.rate} hit rate`);
}

function trend(checks) {
  if (checks.length < 2) return null;
  const dots = checks.toReversed().map((c, i) => {
    const y = c.builds.filter(hit).length / c.builds.length;
    return { x: i / (checks.length - 1), y, at: day(c.time), title: `${c.check} · ${percent(y)}` };
  });
  return small({ name: "Depot hit rate by check", says: "Share restored per check, oldest first", dots, lines: [dots] });
}

export function transfers(b) {
  // Older workers report one size for both directions.
  if (!b.sent_bytes && !b.reused_bytes) return b.bytes ? size(b.bytes) : "";
  return [b.bytes && `${size(b.bytes)} downloaded`, b.reused_bytes && `${size(b.reused_bytes)} reused on worker`,
    b.sent_bytes && `${size(b.sent_bytes)} uploaded`].filter(Boolean).join(" · ");
}

function buildRow(c, b) {
  const timings = [!hit(b) && `lookup ${ms(b.lookup_ms)}`, !hit(b) && b.build_ms && `build ${ms(b.build_ms)}`, b.upload_ms && `upload ${ms(b.upload_ms)}`].filter(Boolean).join(" · ");
  return line("li", { sign: dot("closed"), title: c.check, time: day(c.time), loud: true,
    by: [cache(b) ? null : pack(b), c.stage, detail(b), timings, transfers(b)].filter(Boolean).join(" · ") });
}

export function view(checks) {
  const builds = checks.flatMap(c => c.builds), s = summarize(builds);
  const storage = checks.find(c => c.builds.some(b => b.limit)), sample = storage?.builds.findLast(b => b.limit);
  const packs = [...new Set(builds.map(pack))];
  return [el("h2", "", "Depot"),
    el("p", "detail", `${plural(checks.length, "recent check")} in this project · ${day(checks.at(-1).time)} to ${day(checks[0].time)}`),
    el("ul", "measures",
      measure("Hit rate", s.rate, `${s.hits} of ${builds.length}`, trend(checks)),
      measure("Restored", size(s.bytes), s.reused ? `${size(s.reused)} from worker storage` : ""),
      s.sent ? measure("Snapshots uploaded", size(s.sent)) : null,
      measure("Reused after waiting", s.together.toString()),
      measure("Local fallbacks", s.fallback.toString()),
      s.avoided == null ? null : measure("Build time avoided", ms(s.avoided), "estimated")),
    s.avoided == null ? null : el("p", "detail", "Sum of original build times for restored outputs, before transfer and wait time. Builds can overlap."),
    sample ? el("h3", "part", "Shared storage") : null,
    sample ? el("ul", "measures", measure("Used", size(sample.used ?? 0), `of ${size(sample.limit)}`,
      strip(`${percent((sample.used ?? 0) / sample.limit)} used`, [{kind: "kept", size: (sample.used ?? 0) / sample.limit}, {kind: "ran", size: 1 - (sample.used ?? 0) / sample.limit}]))) : null,
    sample ? el("p", "detail", `Sampled at ${day(storage.time)} · ${plural(sample.evicted ?? 0, "eviction")} since Depot started`) : null,
    el("h3", "part", "Hit rate by pack"),
    el("ul", "measures", ...packs.map(name => {
      const group = builds.filter(b => pack(b) === name), totals = summarize(group);
      return measure(name, totals.rate, `${totals.hits} of ${group.length}`);
    })),
    el("h3", "part", "Recent lookups"),
    el("ul", "jobs", ...checks.flatMap(c => c.builds.map(b => buildRow(c, b))))];
}
