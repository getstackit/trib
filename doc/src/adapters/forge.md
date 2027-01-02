# Forge

To require [approval](../landing.md#asking-for-a-persons-approval), configure the [GitHub adapter](#with-github) or provide your own.

## Pull requests and reviews

```json
{"version": 1, "ask": "pulls", "remote": "origin", "target": "main",
 "branches": ["add-report", "user-api"]}
```

```json
{"pulls": [{"branch": "add-report", "into": "main", "number": 12, "title": "Add a report",
  "url": "https://github.com/o/r/pull/12", "author": "bo", "draft": false, "head": "5db743e8…",
  "reviews": [{"by": "ann", "says": "approved", "commit": "5db743e8…"}]}],
 "commit_url": "https://github.com/o/r/commit/{commit}",
 "new_pull_url": "https://github.com/o/r/compare/main...{branch}?expand=1&title={title}"}
```

- **One pull request for each branch:** the open one into the target, or else the newest open one.
- **`reviews`** has the last word of each person who may change the repository, `approved` or `changes`, and the full hash that they
  looked at. Give the `time` if the forge doesn't know the commit. Leave out comments, programs, and people who can only read. Don't drop
  reviews of older commits, since trib decides whether they count.
- **`stacked`** says that the forge has it in a stack, and won't let its base change.
- **`closed`** can have the newest pull request of branches without an open one, with its `head`, when it `ended`, and whether it was
  `merged`. trib doesn't land that `head` unless it was.

When a project opts in, use these on open pull requests from its repository. Count only people who may change it.

| Field | When to give it |
|---|---|
| `submit` | `true` to queue exactly this `head` once it is approved. Leaving it out later withdraws it |
| `cancelled` | When somebody last asked to take it out. Leave out `submit` until somebody approves it or asks again after that |
| `again` | Last request to land or retry `head` if trib handed it back |

Match land and retry commands to `head`. For time-only commands, look up the branch in `observed`. Require a matching `commit` and a time
from `since` through `observed_at`.

## News from the forge

Whatever arrives at the page's `/hooks/forge` goes to the adapter on the machine that runs `trib serve`, so that trib looks sooner:

```json
{"version": 1, "ask": "news", "headers": {"x-github-event": "push", "x-hub-signature-256": "sha256=…"},
 "body": "eyJyZWYiOiAicmVmcy9oZWFkcy9hZGQtcmVwb3J0In0="}
```

```json
{"news": [{"kind": "pushed", "branch": "add-report"}]}
```

**Check the signature** of `body`, which is in base64, because anyone can send something there. If it isn't from the forge, answer
`{"refused": true}`. The other kind is `pull-changed`, also for reviews and comments. Leave out `branch` if you don't know it, and give an
empty list for anything else.

## Showing progress on the forge

With `trib watch -land -forge-status URL`, trib asks this for each open pull request, and for what became of it:

```json
{"version": 1, "ask": "status", "remote": "origin", "target": "main", "commit": "5db743e8…", "state": "pending",
 "place": "line", "description": "2nd in line", "details": "", "url": "https://trib.example.com/queue"}
```

Use `number` to update the pull request and `approved_by` to name approvers when supplied.
Answer `{"sent": true}`. The same can come twice. `state` is `pending`, `success`, `failure` or `error`. For a forge that can show more,
`place` is `outside` (not queued), `approval`, `line`, `checks`, `back` (handed back) or `landed`.

## What is in the way

trib asks what on the forge would keep it from landing, for `trib doctor` and `trib status`. It never holds up work:

```json
{"version": 1, "ask": "obstacles", "remote": "origin", "target": "main"}
```

```json
{"obstacles": [{"what": "the ruleset \"checks\" requires a pull request for main", "url": "https://example.com/settings/rules/1", "refuses": true}]}
```

`refuses` means that the forge won't take what trib pushes. Leave it out for what only competes with trib, such as merging by itself. Fail
if you can't tell, since an empty list says that nothing is in the way.

## With GitHub

- **Token.** `TRIB_ADAPTER_GITHUB_TOKEN` is a fine-grained token for the repository with read access to pull requests. To
  [show progress on GitHub](../landing.md#showing-it-on-github), it also needs write access to commit statuses, or a GitHub App write
  access to checks. For another server, see [GitHub Enterprise](../monitoring.md#github-enterprise).
- **Webhook.** To hear from GitHub at once, [add one](../monitoring.md#watching-from-a-server).
- **Limits.** GitHub's 5,000 requests an hour are enough for about 35 branches with a pull request.
- **Forks.** Their pull requests aren't shown, because trib only lands branches of the repository.
- **Approving.** Press "Approve", or write `approve`, `approved` or `/approve` and nothing else in a review or a comment. After `/approve`
  there can be more text. GitHub has no button for your own pull requests, which include those that agents open with your account.
  An agent with your account can write it too, so give agents one of their own to rule that out.
- **Comments right after a push.** A comment counts for what trib had seen on the branch by then, so trib may ask for another
  approval.
- **Rules on GitHub.** If main needs a pull request there, let trib's login bypass that. Leave "Dismiss stale approvals" off, because
  handing work over adds a commit. trib checks that itself.
- **Stacked pull requests** wait until their base is the branch that they land on. GitHub changes it if you delete the branch below once
  that is merged.

### Adding a checkbox

To let people queue work from the conversation, turn on the [check](../landing.md#showing-it-on-github).
Give the watcher's GitHub App write access to **Issues** or **Pull requests** and accept the change on its installation.
Set `TRIB_ADAPTER_GITHUB_COMMENT` on the watcher to the app name from its URL. For `github.com/apps/trib-shop`, use `trib-shop`.
This covers all projects on that watcher.

If you can't edit the checkbox, use a [comment](../landing.md#submitting-from-github).
