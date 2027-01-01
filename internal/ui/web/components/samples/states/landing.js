// What lands now.
import { ago, all, but, minutes, named, running, snapshot } from "../project.js";
import { request } from "../work.js";
import { pool } from "../workers.js";

// together is a group of work that lands at once, with a stack of which one step is still queued.
// The checks get what is given besides.
const together = (...checks) => snapshot((d, { queue: q }) => {
  const at = { since: ago(95) }, on = (name, below, title, state) => request(name, title, named.ann, state, { ...at, on: below, time: minutes(14) });
  q.requests = [request("cart/total", "Round totals in the cart the way the receipt does", named.sam, "checking", { ...at, time: minutes(21) }),
    request("search/index", "Index products by name, brand and the words that people search for", named.ann, "checking", { ...at, time: minutes(16) }), on("search/box", "search/index", "Add a search box to the header of every page", "checking"),
    on("search/filters", "search/box", "Filter results by size, color and what is in stock", "waiting"), request("stock/api", "Read stock from the warehouse API instead of the nightly import", named.lee, "checking", { ...at, time: minutes(9) }), request("mail/queue", "Send mail from a queue, so that a slow provider can’t hold up an order", named.kim, "waiting")];
  q.worker.checks = [{ name: "format", state: "passed", seconds: 1.4, typical_seconds: 1.2, tape: "format" }, ...all(["vet", "types", "licenses", "migrations"], "passed", { reused: true }), ...checks];
  q.worker.pool = { ...pool(), waiting: {}, next: [] };
});
const typically = (seconds, check) => ({ ...check, typical_seconds: seconds });

export default {
  landing: () => together(typically(101, { ...running("test", 40), recheck: "passed on darwin/arm64, rechecking on linux/amd64" }), typically(80, { name: "browsers", state: "passed", seconds: 38, tape: "browsers" })),
  landingSlow: () => together(typically(30, running("test", 94)), typically(30, { name: "browsers", state: "passed", seconds: 41, tape: "browsers" })),
  // The run with this id is among the events below.
  landingAgain: () => { const d = together(typically(101, running("test", 40)), typically(80, { name: "browsers", state: "passed", seconds: 38, tape: "browsers" })); for (const r of d.queue.requests) if (r.state === "checking") r.run = "5"; return d; },
  landingFailed: () => together(typically(101, running("test", 90)), typically(80, { name: "browsers", state: "failed", seconds: 38, tape: "browsers" })),
  batches: () => snapshot((d, { queue: q }) => {
    q.requests = [
      request("cart/total", "Round totals in the cart the way the receipt does", named.sam, "checking", { run: "land", since: minutes(12) }),
      request("mail/queue", "Send receipts from a queue too", named.kim, "checking", { run: "mail", among: 1, ahead: 1, on: "cart/total", since: ago(16) }),
      request("mail/plain", "Send plain text receipts", named.kim, "waiting", { on: "mail/queue" })];
    q.worker.checks = [...but("test"), running("test", 60)];
    q.worker.pool = pool();
    d.batchChecks = { mail: [running("format", 6)] };
  }),
  recovery: () => snapshot((d, { queue: q }) => {
    q.requests = [
      request("cart/total", "Round totals in the cart the way the receipt does", named.sam, "checking", { run: "land", since: minutes(2) }),
      request("stock/api", "Read stock from the warehouse API instead of the nightly import", named.lee, "checking", { run: "stock", among: 2, since: minutes(4) }),
      request("search/index", "Index products by name, brand and the words that people search for", named.ann, "checking", { run: "search", among: 1, since: minutes(3) }),
      request("stock/count", "Count items in the basket, not lines", named.lee, "checking", { run: "stock", among: 2, since: minutes(4) })];
    q.worker.checks = [...but("test"), running("test", 60)];
    q.worker.pool = pool();
    d.batchChecks = { stock: [running("test", 30)], search: all(["test"]) };
  }),
};
