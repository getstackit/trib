# Why TRIB?

When several coding agents work in parallel, the work piles up at the merge. A branch passes its tests, waits for review, and by then three
others have changed `main`. Which checks still count, and whose work needs attention?

With TRIB, an agent hands off a branch with one command, and so can you. A watcher that you run checks the proposed merge,
records the result in Git, and says when a person has to step in.

## Spend CI time on what changed

One agent works on a shop's web app, and another one on its API. Each runs `trib commit` before it hands over its branch, so both changes
pass on their own. Two of the three checks [declare their inputs](checks.md#checking-only-what-a-change-affects) with `files`:

| Check | Files it sees | What the queue does |
| --- | --- | --- |
| Web tests | `web/` | Reuses the web branch's pass |
| API tests | `api/` | Reuses the API branch's pass |
| Checkout | Entire project | Runs once with both changes together |

A rebase doesn't change these inputs, so the passes still count. You can see where each one came from:

```text
$ trib evidence confidence/fast
7870ab22 Land web-work

fast
  web       passed in trib commit, as a06e5d74 says
  api       passed in trib commit, as 831c3ec7 says
  checkout  passed before landing
```

## Keep agents working

An agent runs `trib land` and starts the next branch. If work comes back, `trib explain` has the failure and the commands to reproduce it. The
[agent skill](agents.md) teaches this.

You can [require approval](landing.md#asking-for-a-persons-approval) for paths such as database migrations. The dashboard shows which review
helps the most. Here, two changes wait for pull request #32:

[![The shop dashboard shows two changes waiting on review of the search box, alongside work already being checked.](assets/demos/review.png)](assets/demos/review.png)

## Separate landing from releasing

Fast checks decide what can land. Slower ones run in later [stages](stages.md) while the queue keeps moving. Before you deploy,
`trib promote production` shows what would change and what isn't proven:

[![The production preview shows a verified candidate, the checks behind it and two items worth reviewing.](assets/demos/promotion.png)](assets/demos/promotion.png)

## What you need

- **To try it:** [a local repository](quickstart.md), without a server.
- **To share a queue:** a Git remote with atomic pushes, and a machine that runs `trib watch -land` and can push to `main`. Add
  [workers](monitoring.md#running-checks-on-other-machines) when you need more capacity.
- **Trust in everyone who can push.** Evidence is unsigned, and checks run code from the submitted branch. If you have to verify what every
  contributor claims, TRIB doesn't fit. Read the [trust model](https://github.com/getstackit/trib/blob/main/SECURITY.md) first.

[Adopt TRIB in your project →](adopt.md){ .md-button .md-button--primary data-umami-event="adopt" }
