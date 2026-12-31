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

`trib commit` pushes nothing, so others don't see work until it is handed over or pushed. Announce it from its branch:

```
$ git switch -c add-a-thing
$ trib start "Add a thing"
announced "Add a thing" on add-a-thing
```

That title becomes the title of the landing, unless `trib land -m` gives another. It pushes the commits you have, reserves nothing
and holds nothing up. `trib drop` takes it back, also out of the queue, and leaves the branch.

With `announce: true` in `trib.yaml`, `trib commit` does this itself, with the first line of the commit message.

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

A [merge tool](adapters.md#merging) can settle some of the conflicts that git can't.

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

### Landing each branch separately

Run `trib land` from the bottom up, or `trib land -with-below` on top. A child never lands without its parent, but can
repair it in the same batch. `trib status` shows dependencies. After a rewrite, trib needs a [stack adapter](adapters.md).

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

This runs the [adapter](adapters.md#landing-a-whole-stack) on your machine, so install it there: `trib-stacks-stackit` for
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

By default any branch that somebody hands over can land. With an adapter for your forge, trib holds work until a person approved
its pull request:

```yaml
adapters:
  forge: github
approval: [deploy, "db/migrations"]   # optional
```

The [adapter](adapters.md#forge) needs a login for GitHub. This then holds:

- **An open pull request needs an approval**, for exactly the commits that land. New commits need another one,
  also if they only merge main in.
- **Work without a pull request just lands**, unless it changes a file in `approval` or `trib.yaml` itself. `["**"]` means
  everything. The list on main counts, not the one on the branch.
- **Closing a pull request stops the work**, also what includes its commits, until it is reopened.
- **Work on top of another pull request** waits for that approval too. A stacked pull request has to go into main by the time it
  lands.
- **If trib can't reach GitHub,** newer work waits. If the token can't be replaced soon, take `forge` out of `trib.yaml` with a
  push to main, since that change would wait in the queue too.

For other rules, such as two people or a certain team, use the [hook `risk`](hooks.md#saying-how-risky-work-is).

[![TRIB shows the four search branches and the two changes waiting on review #32](assets/demos/review.png)](assets/demos/review.png)

The landing records the pull request and who approved it:

```
Trib-Pull: 32 by=kim approved=ann url=https://github.com/acme/shop/pull/32
```

### Submitting from GitHub

An approval alone doesn't hand work over. Somebody runs `trib land`, or writes a comment on the pull request:

| Comment | What it does |
|---|---|
| `/trib land` | Approves these commits and queues them. The author can say it too |
| `/trib cancel` | Takes the work out of the queue, whoever queued it |
| `/trib retry` | Queues the same commits again after they were handed back |

Only people who can push count. `@trib-bot land` works as well, but notifies whoever has that name on GitHub. Set
`TRIB_ADAPTER_GITHUB_BOT` on the watcher to use a name of your own.

To have the watcher queue approved pull requests by itself, set `TRIB_ADAPTER_GITHUB_SUBMIT` there to `approved`, or to `label` for
those with the label `trib:land`. This goes for every project of that watcher, and for pull requests from the same repository
into the landing branch that aren't drafts or in a GitHub stack.

If approved work isn't queued, `trib status` and the page say why.

### Showing it on GitHub

`trib watch -land -forge-status https://your-dashboard.example` puts a check called `trib` on each pull request, which says where it
stands. In the image, set `TRIB_FORGE_STATUS`. Everybody who sees the repository sees that address.

It needs a GitHub App with write access to `checks`, or a login that may write commit statuses. It is only green once the work has
landed, so a rule on `main` that requires it needs an exception for trib's own push.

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
