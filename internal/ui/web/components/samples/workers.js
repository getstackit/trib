// The workers, and what they run.
import { ago, snapshot } from "./project.js";

const job = (check, kind, commit, seconds, more) => ({ check, kind, commit, since: ago(seconds), ...more });

export const pool = more => ({ wanted: 2, waiting: { fast: 1 }, next: [job("vet", "fast", "f".repeat(40), 12)], workers: [
  { name: "worker-7f9c", on: "linux/amd64", most: 3, take: { fast: 2, other: 1 }, jobs: [job("test", "fast", "e".repeat(40), 40, { tape: "test" }), job("test", "fast", "f".repeat(40), 31)] },
  { name: "worker-b21d", most: 3, take: { fast: 2, other: 1 }, jobs: [job("soak", "soak", "0001".repeat(10), 74)] }], ...more });

// crew is this many workers, of which every fifth has nothing to do, and one check seems stuck.
export const crew = n => ({ wanted: n, workers: Array.from({ length: n }, (_, i) => {
  const jobs = [["test", 400], ["lint", 7], ["vet", 3], ["test", 50], ["test", 22]].map(([check, seconds], k) => job(check, "fast", "f".repeat(40), i ? seconds % 60 + k : seconds));
  return { name: `worker-${(0x7f9c + i * 4099).toString(16)}`, most: 4 - i % 2, take: { fast: 3, other: 1 }, jobs: i % 5 === 4 ? [] : [jobs[i % 5], ...i % 3 ? [jobs[(i + 2) % 5]] : []],
    done: [["vet", 11, "passed"], ["test", 131, "failed"], ["test", 104, "passed"]].map(([check, seconds, state], k) => ({ ...job(check, "fast", "f".repeat(40), 500 + 200 * k), seconds, state })) };
}) });

export const onDemand = () => ({ on_demand: [
  { name: "cloud", installed: true, jobs: [job("package", "production", "f".repeat(40), 15, { step: "Build archives", url: "https://example.com/build" })],
    queued: [job("Install on Mac", "production", "f".repeat(40), 9, { url: "https://example.com/mac" })],
    done: [{ ...job("integration", "fast", "e".repeat(40), 360), seconds: 73, state: "passed" },
      { ...job("package", "production", "e".repeat(40), 540), seconds: 35, state: "failed", unanswered: true }] },
  { name: "mac", observed: true, done: [{ ...job("install", "preview", "f".repeat(40), 150), seconds: 42, state: "failed" }] },
  { name: "windows", installed: false }] });

export const pooled = more => snapshot((d, { queue }) => { queue.worker.pool = pool(more); });
