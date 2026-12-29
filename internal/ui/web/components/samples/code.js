// What a commit says and changes.
import { minutes, titles } from "./project.js";

const diff = `diff --git a/checkout/NOTES.md b/checkout/ROUNDING.md
similarity index 100%
rename from checkout/NOTES.md
rename to checkout/ROUNDING.md
diff --git a/checkout/basket.go b/checkout/basket.go
index 8c391df..ac87d3b 100644
--- a/checkout/basket.go
+++ b/checkout/basket.go
@@ -12,9 +12,10 @@ type Basket struct {
 func (b Basket) Total() Money {
 	var sum Money
 	for _, i := range b.Items {
-		sum += i.Price * Money(i.Count)
+		// Each line is rounded, as on the receipt.
+		sum += round(i.Price * Money(i.Count))
 	}
-	return sum + b.Shipping
+	return sum + round(b.Shipping)
 }
 
 // Add puts an item in the basket, or one more of it.
diff --git a/web/logo.png b/web/logo.png
index 0928c9c..254a71b 100644
Binary files a/web/logo.png and b/web/logo.png differ
diff --git a/web/money.js b/web/money.js
new file mode 100644
index 0000000..bf31d42
--- /dev/null
+++ b/web/money.js
@@ -0,0 +1,6 @@
+// round goes to the nearest cent, and to the even one from the middle.
+export function round(price) {
+  const cents = price * 100, down = Math.floor(cents);
+  if (cents - down === .5) return (down % 2 ? down + 1 : down) / 100;
+  return Math.round(cents) / 100;
+}
diff --git a/web/total.js b/web/total.js
index b5dfac6..98d4172 100644
--- a/web/total.js
+++ b/web/total.js
@@ -1 +1,4 @@
-export const total = basket => basket.items.reduce((sum, i) => sum + i.price * i.count, 0);
+import { round } from "./money.js";
+
+// The same as checkout/basket.go, so that the page and the receipt agree.
+export const total = basket => basket.items.reduce((sum, i) => sum + round(i.price * i.count), round(basket.shipping));
`;

const basket = `package checkout

import "slices"

// Basket is what somebody is about to buy.
type Basket struct {
	Items    []Item
	Shipping Money
}

// Total is what all of it costs.
func (b Basket) Total() Money {
	var sum Money
	for _, i := range b.Items {
		sum += i.Price * Money(i.Count)
	}
	return sum + b.Shipping
}

// Add puts an item in the basket, or one more of it.
func (b *Basket) Add(item Item) {
	at := slices.IndexFunc(b.Items, func(i Item) bool { return i.ID == item.ID })
	if at < 0 {
		b.Items = append(b.Items, item)
		return
	}
	b.Items[at].Count += item.Count
}
`;

// messages is what message.json has. The second commit brought two with it.
export const messages = params => JSON.stringify({
  ["0001".repeat(10)]: [{ sha: "00a1".repeat(10), title: titles[0], evidence: ["test-orders", "format"], body: "People asked when their order arrives before they pay. The date comes from\nthe warehouse, and is left out if that doesn’t answer within a second.\n\n- the basket and the receipt show it\n- mails don’t yet, see #41" }],
  ["0002".repeat(10)]: [{ sha: "00a3".repeat(10), title: "Forget prices after an hour", body: "Otherwise a new price takes until midnight to show." }, { sha: "00a2".repeat(10), title: "Cache the price list", evidence: ["vet", "test"] }],
}[params.get("of")] ?? [{ sha: params.get("of"), title: "Fix" }]);

// code is what code.json has. Of the files only the basket can be shown whole, by file.txt.
export const code = more => ({ from: "0001".repeat(10), to: "0002".repeat(10), title: "Round totals the same way everywhere", author: "sam", time: minutes(35), diff, ...more });

export const file = params => params.get("commit") === code().from ? basket : basket.replace("sum += i", "// Each line is rounded, as on the receipt.\n\t\tsum += round(i").replace("(i.Count)", "(i.Count))").replace("b.Shipping\n", "round(b.Shipping)\n");
