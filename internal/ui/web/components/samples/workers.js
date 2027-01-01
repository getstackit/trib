// The workers, and what they run.
import { ago, shaOf, snapshot, workerName } from "./project.js";

const job = (check, kind, commit, seconds, more) => ({ check, kind, commit, since: ago(seconds), ...more });

// What runs is the branch with the work on top, so it isn’t on the branch yet.
const merged = shaOf(801), before = shaOf(802);

export const pool = more => ({ wanted: 2, waiting: { fast: 1 }, next: [job("vet", "fast", merged, 12)], workers: [
  { name: workerName(0), on: "linux/amd64", most: 3, take: { fast: 2, other: 1 }, jobs: [job("test", "fast", before, 40, { tape: "test" }), job("test", "fast", merged, 31)] },
  { name: workerName(1), most: 3, take: { fast: 2, other: 1 }, jobs: [job("soak", "soak", shaOf(0), 74)] }], ...more });

export const sharedPool = () => {
  const { workers } = pool();
  return { workers: [
    { ...workers[0], jobs: [], elsewhere: { fast: 2, other: 1 } },
    { ...workers[1], elsewhere: { fast: 1 } },
  ] };
};

// crew is this many workers, of which every fifth has nothing to do, and one check seems stuck.
export const crew = n => ({ wanted: n, workers: Array.from({ length: n }, (_, i) => {
  const jobs = [["test", 400], ["lint", 7], ["test-orders", 3], ["test", 50], ["page", 22]].map(([check, seconds], k) => job(check, "fast", merged, i ? seconds % 60 + k : seconds));
  return { name: workerName(i), visible_cpus: 4, most: 4 - i % 2, take: { fast: 3, other: 1 }, jobs: i % 5 === 4 ? [] : [jobs[i % 5], ...i % 3 ? [jobs[(i + 2) % 5]] : []],
    done: [["vet", 11, "passed"], ["test-search", 131, "failed"], ["test", 104, "passed"]].map(([check, seconds, state], k) => ({ ...job(check, "fast", merged, 500 + 200 * k), seconds, state, memory: 410000000 })) };
}) });

export const onDemand = () => ({ on_demand: [
  { name: "cloud", installed: true, jobs: [job("package", "production", merged, 15, { step: "Build archives", url: "https://example.com/build" })],
    queued: [job("Install on Mac", "production", merged, 9, { url: "https://example.com/mac" })],
    done: [{ ...job("integration", "fast", before, 360), seconds: 73, state: "passed" },
      { ...job("package", "production", before, 540), seconds: 35, state: "failed", unanswered: true }] },
  { name: "mac", observed: true, done: [{ ...job("install", "preview", merged, 150), seconds: 42, state: "failed" }] },
  { name: "windows", installed: false }] });

export const pooled = more => snapshot((d, { queue }) => { queue.worker.pool = pool(more); });
