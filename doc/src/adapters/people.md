# People

`trib serve -people github` runs `trib-people-github` to let people
[sign in to the page](../monitoring.md#signing-in-with-github).

| `ask` | Asks for | Answer |
|---|---|---|
| `sign-in` | where to send someone, who comes back to `back` with `state` | `tool`, its name, and `url` |
| `signed-in` | who that is, given the `query` that they came back with | `id`, which never changes, and `name` |
| `person` | what the account with that `id` and `name` can do in the repository of `remote` | `can`, which is `nothing`, `read` or `push`, and `public`, which says whether anyone can read it |

- `challenge` and `verifier` are for [PKCE](https://datatracker.ietf.org/doc/html/rfc7636), with SHA-256. trib checks `state` itself.
- trib also asks `sign-in` when it starts, so say there what setting is missing.
- If the name belongs to an account with another `id` now, that person can do `nothing`.
- With empty `id` and `name`, return `can: nothing` and the repository's current `public` setting. Only return true when anyone can read it.
- Don't keep what someone's sign-in gives access to.
