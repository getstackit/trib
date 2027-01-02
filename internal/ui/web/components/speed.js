// slower says how many times longer this machine takes than one that has nothing else to do. It
// does the same work each time, of the kind that a redraw is: making elements, and their layout.
// browser_test.go also runs this in pages that can’t import it, so it uses nothing from outside.
export function slower(samples = 5) {
  const usual = 7; // ms
  let fastest = Infinity; // other checks on the same worker make single samples slow
  for (let n = 0; n < samples; n++) {
    const list = document.createElement("ul"), start = performance.now();
    for (let i = 0; i < 1500; i++) list.append(Object.assign(document.createElement("li"), { textContent: "Row " + i }));
    document.body.append(list);
    void document.body.offsetHeight;
    fastest = Math.min(fastest, performance.now() - start);
    list.remove();
    void document.body.offsetHeight;
  }
  return Math.max(1, +(fastest / usual).toFixed(1));
}
