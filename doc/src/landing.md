# Landing and approvals

## Landing work

With `trib watch -land` running on a machine that can push to main, hand over a branch that is ready:

```
$ trib land
handed over add-a-thing, to land on main
next in the queue
```

You don't have to wait. Go on with the same branch, or with one on top of it. If the work comes back, the next `trib commit`,
`trib start` or `trib land` in that clone says so. To wait for an answer:

```
$ trib land -wait 90s
add-a-thing queued, 2 ahead, checking fix-login (3/5 passed), queued for 2s
checking add-a-thing merged with main, test running, checking for 1s
landed on main as 3f2a9c1e, 14s after it was handed over
```

`trib reconcile` shows how the commits on your branch are doing. Name several branches to see them together.

trib merges up to 64 branches with the newest main, runs checks that lack evidence and pushes one merge per branch.
Only the end result is tested, so intermediate commits can be broken. If a check fails, trib tries smaller groups.
It hands work back after a second failure.

**If it comes back,** fix the branch and run `trib land` again. It keeps its place in line. To try the same commits once more,
use `trib land -again`. [Recover from failures](recovery.md) has the rest.

**What you add later isn't handed over** until you run `trib land` again. The earlier commits stay in line by themselves.
Rewriting them, deleting the branch or `trib drop` takes them out.

Before it hands anything over, `trib land` stops if the work

- conflicts with main. `-again` hands it over anyway
- builds on a branch that nobody handed over. Land that first, or both with `-with-below`

### Branches that landed

An hour after work landed, `trib watch -land` deletes its branch on the remote. **This is on unless you turn it off**, also
for work that landed before you had a version that does this.

```yaml
cleanup: 7d # or 90m, 12h and so on, or never
```

See what would go, without deleting anything:

```
$ trib cleanup -dry-run
trib watch -land deletes a branch 1h after its work landed on main. This only shows which.

Due now (1)
  add-a-thing     3f2a9c1e

Due later (1)
  fix-the-thing   91c7d0b2  in 40m

Stay, though main has all of them (1)
  next-thing      5be01f7a  it may be new, without commits of its own yet
```

A branch only goes if trib landed all of it, and no open pull request or other branch needs it. trib only knows about pull
requests with a [forge](#asking-for-a-persons-approval). If you land long-lived branches, such as one for each release, protect
them on the remote or use `cleanup: never`.

`trib events -json` has the commit that each was at. To bring one back:

```
git push origin <commit>:refs/heads/<branch>
```

## Showing what you work on

By default, `trib commit` keeps your work local. To announce it, run `trib start` on your branch.

```
$ git switch -c add-a-thing
$ trib start "Add a thing"
announced "Add a thing" on add-a-thing
```

`trib start` pushes existing commits without reserving files or holding up other work.
Its title becomes the landing title unless you supply another with `trib land -m`.
`trib drop` withdraws the announcement and any queue request, leaving the branch intact.

With `announce: true` in `trib.yaml`, `trib commit` can announce the branch automatically using the first line of your message.
It announces before creating the new commit, so earlier commits can be pushed while the new one stays local.

## Using git commit

You don't need `trib commit`. Git's own hooks can run the checks, and can remind people not to go around trib. Turn them on
once for each clone:

| Command | What it does |
| --- | --- |
| `trib guard on` | Refuses a push to main, and says after a commit which checks have no pass |
| `trib guard -checks on` | Refuses a push to main, and runs the checks on `git commit`. `trib land` from this clone sends the passes along |
| `trib guard -only format,lint on` | The same with only these checks |
| `trib guard -share on` | The same, and puts the evidence in the commit message, for when the watcher or somebody else submits the work |
| `trib guard off` | Removes them |

With a hook manager, run `trib guard pre-commit` as the last step of the `pre-commit` hook, and
`trib guard commit-msg "$1"` in `commit-msg` for `-share`. `trib doctor` says what to add. If your hook already runs one of
these checks, take that out, or it runs twice.

`git push --no-verify` gets past the hooks. To really stop pushes to main, protect the branch where the repository is hosted.

## Conflicts

`trib commit` stops if your work conflicts with main, since it couldn't land. Commit with `git commit`, merge main or restack, and
run `trib commit` on the result. If the work is for another branch, name that with `-ref`.

It only warns about conflicts with work in line, or with a branch that somebody else works on:

```
warning: conflicts with fix/login, which is in line to land, in auth.go. If that lands first, merge origin/main after it has
```

`trib conflicts` compares your last commit with all of that at any time. It changes nothing.

A [merge tool](adapters/merge.md) can settle some of the conflicts that git can't.

## Changing the order

These two hold up everybody else, so agents should leave them to people.

### Putting a change first

```
$ trib prioritize -by "Ann" -why "a refactor keeps getting in its way" feat/batching
```

It is tried next, with what it builds on, and still needs its checks and approvals. Work that conflicts with it waits until it
has landed, for an hour at most if it can't be tried. `trib prioritize -undo feat/batching` puts it back.

### Pausing the queue

```
$ trib pause -by "Ann" -why "moving the database"
$ trib resume -by "Ann"
```

Work can still be handed over, and stays in line. trib doesn't change main meanwhile, but checks, promotions and hotfixes go on.
What is landing at that second may still land.

`trib pause -new` does the opposite: it refuses new work and lands what is in line, to empty the queue.

## Landing a stack

For Stackit worktrees, branch creation and pull requests, see [Using TRIB with Stackit](stackit.md).

### Landing each branch separately

Run `trib land` from the bottom up, or `trib land -with-below` on top. A child never lands without its parent, but can
repair it in the same batch. `trib status` shows dependencies. After a rewrite, trib needs a [stack adapter](adapters/stacks.md#restacking).

### Restacking after a failure

If a parent comes back, fix it, restack and hand over what changed. With `stacks: stackit`, Stackit and
`trib-stacks-stackit` installed, commit the fix on the parent and run these **before pushing**.

```sh
trib land -heal top -dry-run
trib land -heal top
```

Replace `top` with the highest child. This rewrites that chain locally and on origin and requeues it together.
Only use it for branches you handed over from the same Git identity and agent session. Leave the children unchanged
and out of other worktrees. Wait for anyone who [claimed a repair](recovery.md) to release it.
Resolve conflicts by hand. Get fresh approvals where required.

### Landing a stack together

If each branch has a pull request into the one below, land them as one from the top branch. Don't hand over the branches as well.

```sh
trib land --stack --dry-run
trib land --stack
```

This runs the [adapter](adapters/stacks.md#landing-a-whole-stack) on your machine, so install it there: `trib-stacks-stackit` for
`stacks: stackit`, or else `trib-stacks-github` for `forge: github`. If you stop waiting, run the same command again to go on.
`--abort` takes the stack back. If Stackit reused a combined pull request, abort only withdraws a queue request submitted from this
clone for that preparation. To stop an existing request from another submission, ask its submitter to withdraw it.

| | With GitHub alone | With Stackit 0.32 or later |
| --- | --- | --- |
| How | trib points each pull request at main and lands the top one, with your sign-in of `gh` | Stackit makes one pull request of all, and trib lands that |
| Approve | every pull request | the combined one, or every member, at the commits shown |
| If a member changes | approve it again | run the command again |
| To go on elsewhere | only in the same clone | `trib land --stack --resume 27`, with the number of the combined one |

## Asking for a person's approval

Use a [forge adapter](adapters/forge.md) to require pull request approval. GitHub needs a login.

```yaml
adapters:
  forge: github
approval: [deploy, "db/migrations"]   # optional
```

- **An open pull request needs approval** for its current commits. Get another approval after each push, even for a merge from main.
- **Work without a pull request can land** unless it changes `trib.yaml` or a path in `approval` on main. `["**"]` covers every path.
- **Closing a pull request stops its work** and anything based on its commits until it reopens.
- **Stacked work needs the approvals below it.** A stacked pull request must target main before landing.
- **If trib can't reach GitHub,** newer work waits. If you can't replace the token soon, remove `forge` from `trib.yaml` with a push to main.

Use the [hook `risk`](hooks.md#saying-how-risky-work-is) for rules such as two approvers or a specific team.

[![TRIB shows the four search branches and the two changes waiting on review #32](assets/demos/review.png)](assets/demos/review.png)

The landing records the pull request and who approved it:

```
Trib-Pull: 32 by=kim approved=ann url=https://github.com/acme/shop/pull/32
```

### Submitting from GitHub

In the [watcher's comment](adapters/forge.md#adding-a-checkbox), check **Approve and land** for the commit shown, or **Cancel landing** to withdraw it.
After a push, wait for the comment to show the new commit. You can also run `trib land` or write a comment.

| Comment | What it does |
|---|---|
| `/trib land` | Approves and queues these commits, even when the author asks |
| `/trib cancel` | Withdraws any submission of the work |
| `/trib retry` | Requeues the commits that were handed back |

After a push, wait for the watcher to see the commit before commenting to land or retry. A GitHub review of the commit also works.

Only people who can push count. `@trib-bot land` also works and notifies that GitHub account. Set `TRIB_ADAPTER_GITHUB_BOT` on the watcher to change the name.

Set `TRIB_ADAPTER_GITHUB_SUBMIT` on the watcher to `approved` for automatic submission, or to `label` to require `trib:land`. This applies
to every project on that watcher and covers approved, non-draft pull requests from the same repository into the landing branch outside GitHub stacks.

Use `trib status` or the page to see why approved work is still waiting to be queued.

### Showing it on GitHub

Run `trib watch -land -forge-status https://your-dashboard.example` to show a `trib` check on each pull request. Set `TRIB_FORGE_STATUS`
in the image. Anyone who can see the repository sees the address.

Use a GitHub App that can write `checks` or a login that can write commit statuses. The check goes green after landing. If `main` requires it,
exempt trib's push.

## Tuning the queue

`trib bottlenecks` says [what slows landing down](monitoring.md#finding-what-to-speed-up). These help if you have
[workers](monitoring.md#running-checks-on-other-machines) that are idle while work waits:

| Setting | What it does |
| --- | --- |
| `predict_checks: true` in `trib.yaml` | Runs single checks for waiting work as if the current batch had landed |
| `trib watch -land -ahead` | Tests the whole next batch that way, once at least six changes wait. Change that with `-ahead-min` |
| `trib watch -land -split-concurrency 4` | Tests up to four groups at once to find what failed. The default is one |
| `trib watch -land -batch 32` | Tests at most this many branches together. The default is 64, and `0` is no limit |
| `trib watch -land -drain 20s` | Lets a landing finish for this long when the watcher is stopped |

You can start a new watcher before the old one has ended. The newer one takes over, and reuses checks that have passed. Their clocks
have to agree.
