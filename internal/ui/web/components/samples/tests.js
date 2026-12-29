// Single tests.
import { minutes } from "./project.js";

// tested is what tests.json has. The names are long, as they are in many projects.
export function tested(more) {
  const past = (n, usual, failed) => Array.from({ length: n }, (_, i) => ({ time: minutes((n - i) * 45), seconds: failed.includes(i) ? usual * 2.4 : usual * (.9 + (i * 7 % 10) / 40), failed: failed.includes(i) || undefined }));
  const one = (name, check, more) => ({ check, group: "shop/cart", name, runs: 412, failed: 0, flaky: 0, ...more });
  return { updated: minutes(4), known: 774, runs: 412, flaky: 6, wasted: 4980, checks: ["page", "test", "vet"].map(name => ({ name, known: 258, runs: 138, flaky: 2, wasted: 1660 })),
    muted: [
      one("TestCartWaitsForAPrice", "test", { failed: 5, flaky: 3, let: 2, streak: 3, wasted: 1260, past: past(50, 3, [4, 19, 30, 41, 46]), mute: { check: "test", group: "shop/cart", name: "TestCartWaitsForAPrice", by: "Kim on the page", why: "waits for a real clock, mended in cart/clock", time: minutes(2 * 1440), until: minutes(-5 * 1440) }, last: { time: minutes(200), on: "linux/amd64", branch: "mail/queue", title: "Send mail from a queue", said: "price_test.go:31: no price after 2s" } }),
      one("TestMailGoesOut", "test", { failed: 1, flaky: 1, streak: 60, at_least: true, mute: { check: "test", group: "shop/cart", name: "TestMailGoesOut", by: "Claude for Ann", why: "the test server is slow to start", time: minutes(6.6 * 1440), until: minutes(-.4 * 1440) }, last: { time: minutes(9500), title: "Send mail from a queue" } })],
    inactive: [one("TestCartUsesTheOldRate", "test", { group: "old-shop/cart", failed: 2, flaky: 1, last: { time: minutes(2900), on: "linux/amd64", said: "price_test.go:72: missing rate" } })],
    random: [
      one("TestWorkAloneIsTriedUntilThereIsAnAnswer", "test", { failed: 4, flaky: 4, wasted: 1920, past: past(60, 5, [11, 30, 44, 57]), last: { time: minutes(95), on: "linux/amd64", branch: "cart/total", title: "Round totals in the cart", said: "tired_test.go:88: timed out waiting for the second try" } }),
      one("TestAJobSurvivesItsWorker", "test", { failed: 3, flaky: 2, wasted: 1740, past: past(60, 4, [20, 52, 53]), last: { time: minutes(310), on: "linux/amd64", commit: "0002".repeat(10), title: "Send mail from a queue", said: "worker_test.go:141: the job ran twice" } }),
      one("cart > keeps what somebody put in it > after they signed in on another machine", "page", { failed: 1, flaky: 1, wasted: 1320, past: past(9, 2, [0]), last: { time: minutes(1900), title: "Index products by name" } })],
    slower: [one("TestSimulatedCheckouts", "test", { lately: 28.4, usually: 17.1 })],
    skipped: [one("TestPrintsAReceipt", "test", { why: "needs a printer" }), one("TestOldPrices", "test")], ...more };
}
