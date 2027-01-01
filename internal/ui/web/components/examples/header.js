import { showAccount } from "../../parts/account.js";
import { own } from "./tools.js";

export default {
  name: "Header",
  code: "index.html",
  examples: [
    ["", () => own("header", n => {
    n.querySelector("#repo").textContent = "shop";
    n.querySelector("#fresh").textContent = "";
    n.querySelector("#me").append(new Option("Highlight my work"));
  })],
    ["Somebody signed in", () => own("header", n => {
    n.querySelector("#repo").textContent = "shop";
    n.querySelector("#fresh").textContent = "";
    n.querySelector("#me").append(new Option("Highlight my work"));
    showAccount(n, "Ann Lindqvist");
  })],
    ["A guest", () => own("header", n => {
    n.querySelector("#repo").textContent = "shop";
    n.querySelector("#fresh").textContent = "";
    n.querySelector("#me").append(new Option("Highlight my work"));
    n.querySelector("#enter").hidden = false;
  })],
    ["Searching", () => own("header", n => {
    n.querySelector("#find").value = "cart";
    n.querySelector("#fresh").textContent = "";
  })],
    ["The sign-in ended", () => own("header", n => {
    n.querySelector("#repo").textContent = "shop";
    n.querySelector("#fresh").textContent = "";
    n.querySelector("#me").append(new Option("Highlight my work"));
    n.querySelector("#enter").hidden = false;
  })],
  ],
};
