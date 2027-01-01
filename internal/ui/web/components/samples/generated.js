// What the shop's people and agents did lately. Its shape is that of trib's own last weeks: most
// work lands by itself and some in groups, a few pieces wait for long, and nights are quiet. The
// numbers are random but the same on each load, so that pictures and tests can be compared.

// random returns a function that gives the same numbers for the same seed.
export function random(seed) {
  let a = seed;
  return () => {
    a = a + 0x6d2b79f5 | 0;
    let t = Math.imul(a ^ a >>> 15, 1 | a);
    t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t;
    return ((t ^ t >>> 14) >>> 0) / 2 ** 32;
  };
}
const among = (next, all) => all[Math.floor(next() * all.length)];
const hex = (seed, length) => { const next = random(seed); return Array.from({ length }, () => Math.floor(next() * 16).toString(16)).join(""); };

// skewed is mostly near usual and now and then many times that, as real times are.
export const skewed = (next, usual, spread = .3) => usual * Math.exp(spread * Math.sqrt(-2 * Math.log(1 - next())) * Math.cos(2 * Math.PI * next()));

// shaOf is the commit with this number. Those on main count from 0, the newest.
export const shaOf = n => hex(n + 101, 40);
export const short = n => shaOf(n).slice(0, 8);
export const workerName = n => `checks-7d9f8b6c5-${(hex(n + 9001, 8) + "x2k9q").slice(0, 5)}`;

export const named = { ann: "Ann Lindqvist", sam: "Samuel Okafor", kim: "kimtran", lee: "Lee Castellanos-Whitfield", jo: "Jo Park", max: "Maximilian Brandt", priya: "Priya Raman" };
export const people = Object.values(named);
export const session = (person, n) => ({ name: n ? "claude-code" : "codex", session: hex(person.length * 977 + person.charCodeAt(0) * 31 + n, 32).replace(/^(.{8})(.{4})(.{4})(.{4})/, "$1-$2-$3-$4-") });

// The checks, with their usual seconds.
export const usual = { format: 1.2, lint: 41, vet: 12, types: 23, licenses: 2.1, "api-docs": 4.4, migrations: 29, test: 104, "test-orders": 88, "test-search": 61, "test-mail": 37, page: 52 };
export const checks = Object.keys(usual);

// What was changed, newest first, and where. The first few are what the examples are about.
const changes = [
  ["cart", "Show delivery dates in the basket and on the receipt"],
  ["prices", "Cache the price list for an hour instead of until midnight"],
  ["pay", "Say which card was declined, and what the bank said about it"],
  ["search", "Sort search results by price when somebody asks for the cheapest"],
  ["web", "Load product photos later, so that the first page opens on slow phones"],
  ["cart", "Keep the basket for a week"],
  ["mail", "Send receipts as plain text too, for mail programs that don’t show pictures"],
  ["checkout", "Check addresses before paying"],
  ["checkout", "Round totals the same way on the server, in the browser and in the export for accounting"],
  ["checkout", "Remove the old checkout"],
  ["login", "Let people change their email without losing their orders"],
  ["search", "Count views of each product"],
  ["docs", "Describe the orders API with an example for each call"],
  ["prices", "Move prices to their own table"],
  ["pay", "Retry a payment once if the bank doesn’t answer within ten seconds"],
  ["stock", "Stop selling the last item twice when two people pay at the same moment"],
  ["build", "Update the image library to 3.4.1"],
  ["web", "Fix the menu that covers the search field on narrow phones"],
  ["mail", "Log why a mail bounced"],
  ["orders", "Export orders of a month without reading them all into memory"],
  ["orders", "Test refunds of orders that were paid with a gift card"],
  ["login", "Expire sessions after 30 days instead of never"],
  ["search", "Rebuild the search index in the background and swap it once it is complete"],
  ["stock", "Read delivery slots from the warehouse"],
  ["web", "Use the same button everywhere"],
  ["prices", "Show prices without tax to companies, as the law in Austria asks for"],
  ["checkout", "Fix a crash when the basket is empty"],
  ["ops", "Alert when no order came in for 15 minutes during the day"],
  ["orders", "Add an index on orders.customer_id, since the history of large customers took 8 seconds"],
  ["docs", "Explain how to run the shop on your own machine"],
  ["pay", "Accept invoices for companies up to 5,000 €"],
  ["web", "Translate the checkout to Dutch and Polish"],
  ["cart", "Merge the baskets of two devices when somebody logs in"],
  ["mail", "Wait longer between tries when the mail server is busy"],
  ["build", "Run the slowest tests first"],
  ["search", "Ignore accents, so that “creme” finds “crème”"],
  ["login", "Limit wrong passwords to ten per hour and address"],
  ["stock", "Warn the buyers when fewer than ten of a product are left"],
  ["orders", "Keep the reason when an order is canceled"],
  ["checkout", "Don’t ask for a phone number when nothing is delivered"],
  ["web", "Remove unused styles"],
  ["ops", "Keep database backups for 90 days, and try to restore one each week"],
  ["prices", "Fix discounts that were counted twice for products in two categories"],
  ["pay", "Move the keys for the test bank out of the repository"],
  ["orders", "Let support search for orders by the last four digits of the card"],
  ["mail", "Preview order mails without sending them"],
  ["search", "Fix typos in the names of filters"],
  ["cart", "Say when something in the basket has sold out since it was put there"],
  ["build", "Update to Go 1.27"],
  ["stock", "Import stock counts in batches of 500"],
  ["login", "Send a mail when somebody logs in from a new country"],
  ["web", "Keep the scroll position when going back to the results"],
  ["checkout", "Save the address only when people ask for it"],
  ["orders", "Speed up the order list for support from 2.4 s to 200 ms"],
  ["docs", "List all settings"],
  ["ops", "Write request logs as JSON, with the order and the session in each line"],
  ["prices", "Round prices in Swiss francs to five centimes"],
  ["pay", "Say what a refund still waits for"],
  ["search", "Show related products below an empty result"],
  ["cart", "Delete baskets that nobody opened for a year"]];

export const titles = changes.map(([, title]) => title);
const slug = title => title.toLowerCase().replace(/[^a-z0-9]+/g, "-").split("-").slice(0, 4).join("-");

// history is what landed, newest first, with the minutes since then.
export function history() {
  const next = random(20), all = [];
  let ago = 9;
  while (all.length < changes.length) {
    const together = all.length < 3 ? 1 : among(next, [1, 1, 1, 1, 1, 1, 1, 2, 2, 3, 5]);
    const run = hex(5000 + all.length, 12), landed = next() < .3;
    for (let n = 0; n < together && all.length < changes.length; n++) {
      const i = all.length, [folder, title] = changes[i], author = among(next, [named.ann, named.ann, named.ann, named.sam, named.sam, named.kim, named.kim, named.lee, named.priya, named.max, named.jo]), agent = next();
      all.push({ sha: shaOf(i), title, author, person: author, ago: ago + n / 100, branch: `${folder}/${slug(title)}`, run, together, waited: landed ? 6 + 5 * next() : Math.min(4300, skewed(next, 290, .8)),
        ...agent < .78 ? { agents: [session(author, Math.floor(agent * 9) % 3)] } : {} });
    }
    ago += all.length > 34 && ago < 700 ? 610 : 4 + skewed(next, 17, 1);
  }
  return all;
}
