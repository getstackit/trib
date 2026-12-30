// Turns what someone looks at into the page's address and back. The path says what that is,
// such as promote/production/74d9a485df14 or landing. The rest is in the query: a search, how
// work is grouped, whose stands out, and what is open.

import { names } from "./names.js";

// root is where the page is. The path of the address is below it, so nothing can be asked for
// relative to that. trib serve puts the version in front of the page's files, see files.go.
export const root = new URL(import.meta.url.replace(/(\/v\/[0-9a-f]+)?\/[^/]*$/, "/"));
export const below = path => new URL(path, root);

// What `show` in the view is, and its path. The page of all releases is environments here, because
// "releases production" is what went to one of its channels. trib serve has the paths too, in address.go.
const places = {
  main: "history", events: "events", needs: "needs", groups: "groups", away: "away", environments: "releases", workers: "workers", tests: "tests", quarantine: "quarantine",
  ...Object.fromEntries(Object.entries(names).filter(([, n]) => n.path).map(([key, n]) => [key, n.path])),
};
// The same for one thing of many, whose name follows.
const kinds = { stage: "stages", commit: "commits", run: "runs", dial: "dials", worker: "workers", output: "output", releases: "releases", rollback: "rollback" };
const reversed = of => Object.fromEntries(Object.entries(of).map(([key, path]) => [path, key]));
// Links to what a place was called before still work.
const former = { environments: "environments", ...Object.fromEntries(Object.entries(names).flatMap(([key, n]) => n.former.map(path => [path, key]))) };
const placeAt = { ...former, ...reversed(places) }, kindAt = reversed(kinds);

// How much of a hash is in an address.
const enough = 12;
const hash = commit => /^[0-9a-f]{40,}$/.test(commit) ? commit.slice(0, enough) : commit;

// Slashes stay as they are, because they are allowed in both and easier to read.
const readable = text => text.replaceAll("%2F", "/");

function pathOf({ show, stage, commit }) {
  if (show === "promote") return ["promote", stage, hash(commit)].filter(Boolean).join("/");
  if (places[show]) return places[show];
  const [, kind, name] = show.match(/^(\S+) (.+)$/s) ?? [];
  return kinds[kind] ? `${kinds[kind]}/${readable(encodeURIComponent(kind === "commit" ? hash(name) : name))}` : "";
}

const single = ["track", "find", "feed", "by", "me", "code"];
// The code of a commit, or of all between two, goes by hashes.
const brief = { code: name => name.split("..").map(hash).join("..") };

// How the page is laid out isn't what someone looks at, so it isn't in the address.
export const layout = ["times", "events", "labels"];

// write returns the address of a view, below the root.
export function write(view) {
  const query = new URLSearchParams(single.filter(name => view[name]).map(name => [name, brief[name]?.(view[name]) ?? view[name]]));
  for (const key of view.open) {
    if (key.startsWith("piece ")) query.append("work", key.slice(6));
    else if (!layout.includes(key)) query.append("open", key);
  }
  for (const key of view.unfold) query.append("unfold", key);
  const path = pathOf(view);
  return query.size ? `${path}?${readable(String(query))}` : path;
}

// parse returns the view that an address is of. Show is empty if it doesn't say.
export function parse(url) {
  const [first, ...rest] = url.pathname.slice(root.pathname.length).split("/").map(decodeURIComponent), query = url.searchParams;
  const view = { show: "", stage: "", commit: "", unfold: new Set(query.getAll("unfold")),
    open: new Set([...query.getAll("work").map(name => `piece ${name}`), ...query.getAll("open")]) };
  for (const name of single) view[name] = query.get(name) ?? "";
  const name = rest.join("/");
  if (first === "promote" && name) [view.show, view.stage, view.commit] = ["promote", rest[0], rest[1] ?? ""];
  else if (Object.hasOwn(kindAt, first) && name) view.show = `${kindAt[first]} ${name}`; // workers is also a place
  else if (Object.hasOwn(placeAt, first)) view.show = placeAt[first];
  // A landing run opened in the list of events before it had a view.
  const run = [...view.open].find(key => key.startsWith("event run "));
  if (run) {
    view.open.delete(run);
    view.show = run.slice(6);
  }
  return view;
}
