import { view } from "../depot.js";

export default { key: "depot", instead: "workers", here: page => Boolean(page.data.depot?.length), draw: page => view(page.data.depot) };
