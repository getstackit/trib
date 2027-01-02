# Stacks

Use a stack adapter to tell trib which branch each change builds on. See [Landing a stack](../landing.md#landing-a-stack).

```json
{"version": 1, "ask": "stacks", "remote": "origin", "target": "main",
 "branches": ["user-api", "user-model"]}
```

```json
{"branches": [{"name": "user-api", "on": "user-model"}, {"name": "user-model", "on": "main"}]}
```

An optional `scope` on each branch names its task. Resolve inherited scopes before returning them.

Leave out branches that the tool doesn't know, and trib goes by their commits. To hold a branch that somebody locked in the tool, say why and
what to do about it, as in `"locked": "it is locked in Stackit. Run stackit unlock on user-api"`.

## Stackit and GitHub

| | `stackit` | `github` |
|---|---|---|
| Reads | what `stackit submit` pushed | the base of each open pull request |
| Needs | only git | `TRIB_ADAPTER_GITHUB_TOKEN`, which can read pull requests |
| Holds back | branches locked with `stackit lock` | none |
| Lands a stack whole | with one more pull request, by `stackit merge` 0.32 or newer | with its own pull requests |

If the forge adapter is `github` and all your branches have pull requests, you need no adapter for stacks. If you name one, it counts
in place of what the pull requests say. Stackit only publishes what a branch is on with `stackit submit`, so without that, hand over parents first.

## Local branches

For the optional `"ask": "local-stacks"` question, read `branches` in the current clone without fetching or moving refs.
Use the same reply as `stacks`. Include the open pull request number in `pull` when known. The client
uses these answers for previews. The watcher uses only published relationships.

## Restacking

For [`land -heal`](../landing.md#restacking-after-a-failure), the optional `"ask": "restack"` takes `parent`, its corrected
`commit` and `top`. Return `branches` from the first child through `top`, each with `name`, old parent `base`, and tips `before`
and `after`, all commits in full. Add the objects locally without moving refs. To move tracking metadata with a branch,
include `ref` (`refs/<adapter>/metadata/<name>`) and its `old` and `new` object IDs. Fail on conflicts or locks.

## Landing a whole stack

[`trib land --stack`](../landing.md#landing-a-stack-together) asks the adapter on the machine of whoever runs it, with their login.
Refuse these questions if you can't do that. Each has 5 minutes.

```json
{"version": 1, "ask": "prepare", "remote": "origin", "target": "main", "branch": "user-api"}
```

```json
{"members": [
  {"branch": "user-model", "commit": "1f0aa9c2…", "into": "main", "number": 11, "url": "https://…"},
  {"branch": "user-api", "commit": "5db743e8…", "into": "user-model", "number": 12, "url": "https://…"}],
 "keep": "stack"}
```

1. **Without `plan`,** say what is in the stack, from the bottom up, and change nothing. trib checks the commits and approvals. It hands
   `keep` back as it is, and shows `notes` to the person.
2. **With that answer as `plan`,** prepare the pull requests, so that the forge shows them as merged once the top one is on the
   target. trib may ask this again after an interruption. If it fails, leave things as they were.
3. **For `finish`,** clean up if `landed` is true, and put everything back if it is false. Answer `{"done": true}`.

<!-- not tested: the plan is left out -->

```json
{"version": 1, "ask": "finish", "remote": "origin", "target": "main", "landed": true, "plan": {…}}
```

A tool that makes one more pull request of the whole stack says `"combines": true`, and has it in `combined` once it is there. It may be
nothing but a clean merge of the top member into a commit of the target. Set `"reused": true` when the combined pull request already
existed before this preparation, so abort preserves it and any request that came from another submission.
To go on with one from another machine, trib asks with its `number`
in place of `branch` and `plan`. Answer with the plan that it was made with, even if it is closed by then.

**With GitHub,** the login has to be able to write pull requests. It is `TRIB_ADAPTER_GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or that of
`gh`. The adapter dissolves the stack on GitHub, and makes it again if the work comes back.
