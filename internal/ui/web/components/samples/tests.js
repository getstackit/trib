// Single tests.
import { history, minutes, named, random, shaOf, skewed } from "./project.js";

// What fails at random, the most first, besides those below: where it is, its check and usual seconds.
const others = [
  ["shop/internal/orders", "TestExportWritesAMonthOfOrdersWithoutReadingThemAll", "test-orders", 9], ["shop/internal/orders", "TestRefundsArePaidOnce/when_two_people_press_the_button_at_the_same_moment", "test-orders", 4],
  ["shop/internal/search/index", "TestTheIndexIsSwappedOnceItIsComplete", "test-search", 12], ["checkout.spec.ts", "checkout > on a phone > the keyboard doesn’t cover the button that pays", "page", 7],
  ["shop/internal/mail", "TestRetriesWaitLongerEachTime", "test-mail", 3], ["shop/internal/stock", "TestTheLastItemIsSoldToOneOfTwoBuyers", "test-orders", 2],
  ["shop/internal/login", "TestSessionsEndAfterThirtyDays", "test", 1], ["search.spec.ts", "search > results keep their place > after going back from a product", "page", 6],
  ["shop/internal/prices", "TestPricesAreReadAgainAfterAnHour", "test", 2]];

// tested is what tests.json has. The names are long, as they are in many projects.
export function tested(more) {
  const next = random(7), past = (n, usual, failed) => Array.from({ length: n }, (_, i) => ({ time: minutes((n - i) * 45), seconds: skewed(next, usual * (failed.includes(i) ? 2.4 : 1), .15), failed: failed.includes(i) || undefined }));
  const one = (name, check, more) => ({ check, group: "shop/internal/checkout/cart", name, runs: 412, failed: 0, flaky: 0, ...more });
  const often = others.map(([group, name, check, usual], i) => {
    const failed = Array.from({ length: Math.ceil(3 - i / 3) }, () => Math.floor(next() * 60)), { title, sha } = history()[i + 2];
    return one(name, check, { group, runs: Math.floor(120 + next() * 290), failed: failed.length, flaky: failed.length, wasted: skewed(next, 260) * failed.length, past: past(60, usual, failed), last: { time: minutes((60 - Math.max(...failed)) * 45), on: "linux/amd64", commit: sha, title } });
  });
  const known = { test: 981, "test-orders": 604, "test-search": 318, "test-mail": 142, page: 173 };
  return { updated: minutes(4), known: 2218, runs: 1346, flaky: 12, wasted: 11460, checks: Object.entries(known).map(([name, known], i) => ({ name, known, runs: 412 - 60 * i, flaky: [4, 3, 1, 1, 3][i], wasted: [3660, 2900, 1700, 700, 2500][i] })),
    muted: [
      one("TestCartWaitsForAPrice", "test", { failed: 5, flaky: 3, let: 2, streak: 3, wasted: 1260, past: past(50, 3, [4, 19, 30, 41, 46]), mute: { check: "test", group: "shop/internal/checkout/cart", name: "TestCartWaitsForAPrice", by: `${named.kim} on the page`, why: "waits for a real clock, mended in cart/clock", time: minutes(2 * 1440), until: minutes(-5 * 1440) }, last: { time: minutes(200), on: "linux/amd64", branch: "mail/queue", title: "Send mail from a queue, so that a slow provider can’t hold up an order", said: "price_test.go:31: no price after 2s" } }),
      one("TestMailGoesOut", "test", { failed: 1, flaky: 1, streak: 60, at_least: true, mute: { check: "test", group: "shop/internal/checkout/cart", name: "TestMailGoesOut", by: "Claude for Ann Lindqvist", why: "the test server is slow to start", time: minutes(6.6 * 1440), until: minutes(-.4 * 1440) }, last: { time: minutes(9500), title: "Send mail from a queue, so that a slow provider can’t hold up an order" } })],
    inactive: [one("TestCartUsesTheOldRate", "test", { group: "shop/old/cart", failed: 2, flaky: 1, last: { time: minutes(2900), on: "linux/amd64", said: "price_test.go:72: missing rate" } })],
    random: [
      one("TestCheckoutRetriesThePaymentUntilTheBankAnswers", "test", { failed: 4, flaky: 4, wasted: 1920, past: past(60, 5, [11, 30, 44, 57]), last: { time: minutes(95), on: "linux/amd64", branch: "cart/total", title: "Round totals in the cart the way the receipt does", said: "payment_test.go:88: timed out waiting for the second try" } }),
      one("TestAnOrderIsMailedOnceAlthoughTheQueueRestarts", "test", { failed: 3, flaky: 2, wasted: 1740, past: past(60, 4, [20, 52, 53]), last: { time: minutes(310), on: "linux/amd64", commit: shaOf(1), title: "Send mail from a queue, so that a slow provider can’t hold up an order", said: "queue_test.go:141: the order was mailed twice" } }),
      one("cart > keeps what somebody put in it > after they signed in on another machine", "page", { failed: 1, flaky: 1, wasted: 1320, past: past(9, 2, [0]), last: { time: minutes(1900), title: "Index products by name, brand and the words that people search for" } }), ...often],
    slower: [one("TestSimulatedCheckouts", "test", { lately: 28.4, usually: 17.1 })],
    skipped: [one("TestPrintsAReceipt", "test", { why: "needs a printer" }), one("TestOldPrices", "test")], ...more };
}
