# Landing and approvals

## Showing what you work on

A branch shows up in `trib status` and on the page once it has been pushed with a commit
that main doesn't have. To show it from the first minute, before there is anything to push,
announce it from its branch:

```
$ git switch -c add-a-thing
$ trib start "Add a thing"
announced "Add a thing" on add-a-thing
```

The title stays with the branch as commits arrive, and becomes that of the landing, unless
`trib land -m` gives another. You don't have to announce anything: other branches show the
title of their newest commit, and land just the same.

With `announce: true` in `trib.yaml`, `trib commit` does that itself as the checks begin, with the
first line of the commit message, unless the branch has a title already. That pushes the commits
from before, which is why trib doesn't do it unless the project says so.

Run `git log --first-parent --oneline main` to see one line per landing. Each merge uses
the change title as its subject. Its `Trib-Landed` trailer names the branch and submitted commit.

It is only an announcement. It reserves nothing, runs no checks and holds nothing up, so work
that comes to nothing does no harm:

- When it lands, it is gone from the list.
- After 2 hours without a new commit, it says for how long nothing has happened. After a day,
  it folds into one line with others like it, and after two weeks it is left out. Running
  `trib start` again with the same title says that you are still on it.
- `trib drop` clears it right away, and takes it out of the queue if it was handed over. The
  branch and its commits stay, and pushing another commit brings it back.

Starting or dropping work pushes any commits you have made and records the announcement
in a separate Git ref. Neither command adds a commit to your branch or changes what you
have staged. When you hand over the work, the landing request replaces the announcement.

The watcher lists `announcement-refs` in `trib status` when it understands these refs.
Upgrade the watcher first so announcements appear on the page. Older announcements
in branch history still work.

## Landing work

Run `trib watch -land` on one machine that can push to main. Then, from a branch
with finished work:

```
$ trib land
handed over add-a-thing, to land on main
next in the queue
```

Landing goes on by itself, so you don't have to wait. Go on with what comes next, on the same
branch or on one on top of it if it needs this work. If the work comes back, the next `trib commit`,
`trib start` or `trib land` in that clone says so, with the reason and where to mend it. To
wait for the answer, for up to that long, add `-wait`:

```
$ trib land -wait 90s
add-a-thing queued, 2 ahead, checking fix-login (3/5 passed), queued for 2s
checking add-a-thing merged with main, test running, checking for 1s
landed on main as 3f2a9c1e, 14s after it was handed over
```

While you wait, `trib land` names the branch being checked. Once your branch
is in the batch, it shows the individual checks. The clock updates in place
on a terminal. In a log, progress appears when the state changes and once a
minute while the queue or checks stay the same.

trib merges the work into the newest main, runs the checks that the result has no
evidence for, and pushes the merge. If main hasn't moved since you ran `trib
commit`, the files are the same, so nothing has to run again. If it has, that still goes
for checks whose own files didn't change.

While checks run for some work, other work whose checks all have evidence lands ahead of
it. That is only possible if checks declare their files, and only happens if the work
being checked will still need no other check on top of what went ahead. So nothing lands
on a pass that no longer holds, and nobody has to start over.

Work that is queued at the same time lands together, up to 64 branches on one run of
the checks. Each still gets a merge of its own. Set the ceiling with
`trib watch -land -batch 32`, or use `-batch 0` for no ceiling. The watcher can
still try smaller batches after failures. If the checks fail, trib tries half of
them, and so on until it has found the one to hand back. If the check that failed declares
its files, only work that changes some of those can be to blame, or work that changes
trib.yaml. The rest lands first, and doesn't wait for the search.
With multiple groups, the search can try those parts at the same time using
just the checks that failed. Before landing, the assembled work still has
to pass every required check on its own inputs.

Trying halves takes long if each half that is fine has to pass every check. So if a check
failed that usually takes at most 30 seconds, and a quarter of what the slowest one takes,
trib looks for the work to hand back with only that check. The rest then lands on one run of
all of them. With a check that compiles the code, such as `go vet`, this soon finds changes
that git merges but that don't compile together.

After handing something back that it found by trying halves, trib tries half as many at once
as had failed together. If one of those is bad too, it halves again, and each batch that
lands doubles it. A stack isn't cut there if the rest of it comes
next in line. The commits in between weren't checked by themselves: only the
last merge carries the evidence.

Keep building after submitting. When you finish, run `trib reconcile` to refresh the
queue once and see the current branch's committed tip and outstanding requests in
its history. Name local branches together, as in `trib reconcile base feature`, to
include their tips even after they land. A tip marked `landed` is already in the
target's history. An `unsubmitted` tip has no matching request on that branch.
The command prints reasons and next steps for blocked work. It leaves local branches
and files alone. Use `-json` for the same results as data.

If TRIB hands work back for a conflict or a failed check, a waiting
`trib land` prints why and exits with status 1. If you already moved on,
`trib reconcile` shows the result and `trib explain` gives the details. Fix the branch and run
`trib land` again: the branch keeps the place in line that it had, unless main was already broken
without it, because then what mends main has to go first. To have another go with the
same commits, for example because main was broken, run `trib land -again`. A check has to fail
twice before trib hands work back for it, so
that a flaky one rarely does.

Once a check has failed, nothing can land with it, so trib doesn't wait for the slow ones.
The others get 10 more seconds, or as long as it took until then if that is more, so that
you hear about whatever else fails as quickly. trib says which checks it stopped, since
those may fail too. For work that is checked by itself, a check that
usually takes under 30 seconds can go on for that long, if it is quicker than those that
failed. If it fails too, it is the one that trib runs on main, and it says so sooner.

The second try of work that failed by itself doesn't hold up the others. If the first one took
more than half a minute, the work waits beside the line, even if somebody put it first, and
what is behind it goes on. If the second try passes, the work is back in its place. It needs
its checks once more if something else landed meanwhile.

A [merge tool](adapters.md#merging) can settle some of the conflicts that git can't, before
work is handed back for them. There is none unless `trib.yaml` names one, and it runs on your
[workers](monitoring.md#running-checks-on-other-machines) if you have any.

If a check already fails on main without your work, it says so.

`trib land` pushes your branch and a request under `refs/trib/requests/<target>/<branch>`
together. It leaves your commits alone. The request points to a temporary commit whose
parent is the exact tip you submitted. Only that tip becomes the second parent of the
merge. The worker removes the request when it lands or is taken back.

You can go on with the branch after handing it over. The commits you handed over stay in
line, and count as a branch of their own below the newer ones, called `add-a-thing@3f2a9c1e`.
Run `trib land` again when the newer ones are ready, and they come next in line. If the
earlier ones are handed back, fix that on top and run `trib land`: what is on the branch now
is then tried by itself. Work is taken back if you change or remove its commits, delete the
branch, or run `trib drop`. If the branch has a pull request, newer commits need another
approval, so only what you hand over last can land.

You can stop waiting at any time. Running `trib land` again says how the work is doing.
With `--stack` or `-hotfix` it waits unless you add `-no-wait`, because there is more to do
once those have landed.

The remote must support atomic pushes, and the worker needs permission to delete
requests. Some hosted agent environments let a client push branches but no other
refs. There the request is a branch, `trib/requests/<target>/<branch>`, which the
worker removes in the same way. If neither location accepts the request, the
command reports an error and leaves your commits alone.

### Branches that landed

An hour after work landed, `trib watch -land` deletes its branch on the remote. **This is on
unless you turn it off**, also for work that landed before you updated to a version that does
this. Your main branch has all of the commits, so nothing is lost. Say in `trib.yaml` how
long branches should stay:

```yaml
cleanup: 7d # or 90m, 12h and so on, or never
```

A branch only goes if all of this is true:

- trib landed its work, by itself or with a branch on top of it. trib leaves branches alone
  that were merged in another way, and those that have no commits of their own yet.
- Main has all of it, and nobody has pushed to it since.
- No open pull request is from it or into it. trib only knows that with an
  [adapter for the forge](landing.md#asking-for-a-persons-approval), and deletes nothing while that
  can't answer.
- No branch that hasn't landed builds on it.
- Its work wasn't taken out of main again. Whoever mends that may need the branch.

It never deletes the main branch, hotfix branches, or another branch that trib lands work on.
If the remote protects a branch, that stays. If you land long-lived branches with
`trib land`, such as one for each release, protect them or use `cleanup: never`.

You can go on using a branch after it is gone: pushing to it or running `trib land` makes it
again. Your own clone keeps its copy. `trib events` says which branches were deleted, and
`trib events -json` has the commit that each was at, so this brings one back:

```
git push origin <commit>:refs/heads/<branch>
```

To see what would go before it does, run this. It deletes nothing, and also says which
branches stay although main has all of them, and why:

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

It works with any version that runs `trib watch`, so you can look before you update that.

trib looks every 5 minutes and deletes at most 50 at a time, so the first time can take a while.

### Checking ordinary Git commits

Run `trib guard -checks on` once per clone to check staged files on `git commit`
and protect main from direct pushes. Use `trib guard -only format,lint on`
to leave slower checks to the queue. Both replace the post-commit reminder.
Success is quiet. A failed check stops the commit and prints its output.
`trib guard off` removes the installed hooks. The initial commit and branches
without a staged `trib.yaml` pass through.

If you manage hooks yourself, run `trib guard pre-commit` or
`trib guard pre-commit format,lint` as the last step, after any formatters
that change staged files. Replace the matching check command so it runs once.
The hook leaves `trib commit` to do its own checks. Run `trib land` from the
same clone to send the cached results. Skipping the hook leaves missing passes
for the queue.

### Sharing passes when someone else lands

For a pull request submitted by the watcher or another clone, use
`trib guard -share on`. This turns on staged checks and a `commit-msg` hook.
You can combine it with `-only format,lint`. A hook manager can instead run
`trib guard commit-msg "$1"` at the end of its commit message hook.
Git signs and pushes the resulting message as usual. This opt-in mode adds
`Trib-Evidence` lines for matching cached passes, including the platform,
duration and any muted test identifiers. The ordinary `-checks` mode keeps
commit messages unchanged. No extra refs or shared cache server are needed.

The watcher still applies the same evidence and platform rules. Squashing
away trailers or skipping hooks leaves the missing checks for the queue.
Only use evidence from people you trust to push. See [SECURITY.md](https://github.com/getstackit/trib/blob/main/SECURITY.md).

### Keeping work from going around trib

It is easy to run `git push` on main out of habit, or `git commit` where `trib commit` would
have saved landing a run of the checks. Two of git's own hooks can catch that. They are off
until somebody turns them on in a clone:

```
$ trib guard on
on   pre-push     refuses a push to main, and says to use trib land
on   post-commit  says which checks a commit has no pass for, and stops nothing
trib guard off turns them off; git push --no-verify gets past the first one
```

That goes for all worktrees of the clone. `trib guard` alone says whether they are on. If work
lands on another branch, name it with `trib guard -ref trunk on`.

- The first hook only looks at pushes to that branch of `origin`. `git push --no-verify` gets past
  it. trib's own pushes do that too, so landing isn't affected.
- The second one names only the checks that see files which the commit changed. It stays quiet
  about commits of `trib commit` and in a rebase.
- Where trib isn't installed, the hooks do nothing. If a project comes with its own way to run
  trib, name that, as in `trib guard -run script/trib on`.
- With git 2.54 and newer, the hooks are in the clone's git configuration, and run beside those of
  Husky, Lefthook, pre-commit or your own. An older git has only one file for each hook. trib writes
  those if there are none. Otherwise it changes nothing, and prints the line to add to each.
  Only one command in a `pre-push` hook can read what is being pushed, so a hook that already
  reads it has to pass it on.

They prevent mistakes, and stop nobody who wants to get around them. For that, protect the
branch where the repository is hosted. These aren't the [hooks](hooks.md#hooks) in `trib.yaml`, which run
your programs when something happens to work.

### Hearing of conflicts early

`trib commit` and `trib land` stop if your work conflicts with the main branch. It can't land
like that, and whatever passed would have to run again once you merged main:

- `trib commit` looks while the checks begin, stops them, and commits nothing. Commit with
  `git commit`, merge main or restack, settle the conflicts, and run `trib commit` on the result.
  If the work is for another branch, name that with `-ref`.
- `trib land` looks before it hands the work over. `trib land -again` hands it over anyway.

`trib land` also stops if the work builds on a branch that nobody handed over, since that would
land with it. It names the branch. Land that first, or say `-with-below` to land both.

Neither stops for a conflict if `trib.yaml` names a [merge tool](adapters.md#merging), which may settle the
conflict when the work lands. Then they only warn.

They also warn when your work conflicts with work in line, or with a branch that someone else is
working on:

```
warning: conflicts with fix/login, which is in line to land, in auth.go. If that lands first, merge origin/main after it has
```

What to do about those is up to you. A conflict that a whole stack has is one warning,
about the lowest branch that has it. Files that merge cleanly aren't mentioned.

They compare the 50 pieces of work that matter most, those in line first, and go on without
an answer after 10 seconds or if the remote can't be reached. `trib commit` compares with
`main` unless you give it `-ref`. It leaves out branches begun with `trib hotfix`, and
`trib land` doesn't warn about a hotfix or with `--stack`.

### Putting a change first

A change that keeps running into others, or that others wait for, can go before all of them:

```
$ trib prioritize -by "Ann" -why "a refactor keeps getting in its way" feat/batching
```

Without a branch it is about the current one, and hands that over if it wasn't yet. For any
other, the work has to be handed over already. This only changes the order: the change still
needs its checks and approvals.

- It is tried next, with what it builds on and without the rest. If several were put first, they
  go in the order in which that was asked.
- Work that conflicts with it is held until it has landed, and handed back then if it still
  conflicts. If such work is being checked at the time, trib stops that. Other work that is
  being checked goes on and can land before it.
- It stays first until it lands, also if it is handed back or changes. Conflicting work waits
  an hour at most for a change that can't be tried, such as one that needs a fix or an approval.
  What you add to the branch afterwards doesn't go first, unless it fixes what was handed back.
- `trib prioritize -undo feat/batching` gives it its old place back, and `trib drop` ends it too.

`trib status` says what was put first, by whom, and what made way for it. `trib events` has it
as well. Leave it to people to ask for this, since it costs everybody else.

### Pausing the queue

A person can stop landing for a while, such as during an incident or a migration, and trib
does nothing to `main` until somebody resumes it:

```
$ trib pause -by "Ann" -why "moving the database"
$ trib resume -by "Ann"
```

- Work can still be handed over, and stays in line. Whoever waits for it hears who paused
  landing, and why. Checks that run already finish, so what passes them lands right after
  `trib resume`. No others start for work in line.
- trib doesn't revert or quarantine anything on `main` either. It goes on checking what is there
  already, and promotions go on. People can still push to `main` themselves.
- Hotfixes still get to the environment that they are for. `main` gets them after the pause.
- `trib pause -new` does the opposite: `trib land` refuses new work, and what is in line lands.
  That empties the queue. Add `-landing` to pause both. `trib resume` ends both, or just one with
  `-landing` or `-new`.
- What is landing at that very second may still land.

`trib status` and `trib events` say who paused what. The dials don't count the time as waiting.
A pause also outlives a restart of `trib watch`, because it is a branch,
`trib/requests/@pause/main`. If trib can't read that, nothing lands. As with putting a change
first, leave it to people to ask for this.

### Previewing conflicts

To look at any other time, and at all other work, commit and run `trib conflicts`. It compares
the committed HEAD separately with the target (default `main`), queued work and
active or quiet branches from status. Use `-ref` for another target or `-local`
to skip fetching. Staged and unstaged changes stay out of the preview.

Git tries each merge without changing your checkout. The report separates
conflicts from files both sides changed cleanly since their common ancestor.
For other branches, it omits overlaps inherited from the target and conflicts
already present there on paths your branch left alone.
If the reported parent changed, restack with your stacking tool and check again.
A clean preview can change as branches move or multiple changes land together.

`trib conflicts -json` includes the head SHA, each compared tip in `against`,
and the parent in `restack` when needed. A comparison can list `conflicts` or
`shared` paths, or flag unrelated history with `unrelated`. Findings are advisory
and exit successfully. This command never submits work or changes the queue.

### In the queue

`trib status` and the page show what is in the queue. `trib times` shows how long
work waited to land, checks included, and how many landed together.

Each merge records the watcher's build commit as `trib=` and how many checks it ran
as `checked=` in the `Trib-Landed` trailer when its build commit is known. This count
excludes checks covered by evidence or recovered from another watcher.

`trib times -json` lists recent check timings, flaky checks and outages under `stages`.
Each entry in `landed` includes `trib` and `checked` when both are known. Work that
landed together shares the same check count. Zero means the watcher reused all the
results. A missing count means the record doesn't say.

The landing worker reports its build commit, capabilities and active checks under
`refs/trib/workers/<branch>`. Check `trib status` or `trib status -json` (under
`queue.worker`) after a deployment. Compare the version with the intended release.
The worker reports once a minute even when idle. After three minutes without a
report, status shows `quiet`. A network outage can also interrupt reports.
During landing, `trib land` and `trib status` show elapsed check times and the median
of recent successful runs when at least three timings are available.

### Triaging a failed batch

TRIB fills one batch in queue order and runs its checks concurrently. It skips
requests that conflict or need a missing parent. The risk hook can ask for a
request to be tested alone.

With `trib watch -land -split-concurrency 4`, TRIB can investigate a failure
with up to four runs at once, including any landing. The default is one.
This limit applies only while triaging a failure. It does not
limit the number of checks that can run together in one batch.

TRIB narrows the search to changes that could have caused the failure and
tries the failed checks on smaller parts. Cleared work can land while the
search continues. Every landing still has to meet all the requirements on
the combined tree. Matching evidence counts as usual.

### Checking individual inputs before the next batch closes

With a pool of workers, set `predict_checks: true` in `trib.yaml` to let idle
workers start checks on waiting work as if the current batch had landed.
Even one waiting request can get a head start. Later requests can still join
the next batch. If they change the API but leave the web files alone, for
example, the API check stops and the web check can finish.

The watcher tries each check at most once per preview. It skips checks that
need steps or have muted tests. Predictions give way to required work. The
watcher plans the actual batch again and only uses fresh passes that match
its inputs, settings and platform. A failed or interrupted prediction leaves
the check to run as usual. Nothing is added to the submitted commits.

This is off by default. While active, `trib status` lists `predict-checks` on
the landing worker. It takes precedence over `-ahead` and its size threshold.
Both modes pause during failure recovery.

### Testing the next batch before its turn

`trib watch -land -workers ADDR -ahead` puts the next batch together while one is still
being checked, and tests it on top of that one, as if it had landed already. If it does
land, the next batch has a head start, or lands at once. If it doesn't, what was tried on
top of it is given up. The watcher rebuilds the merge and checks the new plan.
When a group is interrupted or its speculative merge is discarded, the
same watcher can reuse individual checks that finished and passed. Each
pass must be at most 30 minutes old and match the new check's inputs,
stage and settings. The usual platform and trust rules still apply.

In queue order, the next batch must have at least six compatible requests
(change this with `-ahead-min`) and at least the median size of the last 20
ordinary batches landed by this watcher, rounded up. The first batch never
waits for more work.

This only uses workers that landing leaves idle, and gives them back when something
urgent comes. While more than a quarter of the last eight batches failed, trib doesn't do
it. Every check must pass on the inputs that will land. TRIB pauses speculation
while investigating a failure.

Even without `-ahead`, work already covered by evidence can pass a running
batch if it leaves that batch's check inputs unchanged.

### Replacing a landing worker

`trib watch -land -drain 20s` gives the active landing up to 20 seconds to finish
on shutdown. The CLI defaults to immediate cancellation. The deployment script
uses 20 seconds. Allow additional time for the final queue report before
forcing the process to exit.

If checks are interrupted, the watcher records completed passes in the shared
queue report. A replacement can reuse them for 30 minutes when the request IDs,
merge tree and check inputs still match. It checks approvals again. Clean runs
and distrusted checks skip this recovery. The primary group also saves completed checks
as the queue updates, so the next watcher can take over before shutdown finishes.
Speculative and split groups start afresh. Running checks restart. A hard kill
before publication can lose this progress.

During a landing, `trib status` shows queue position, time since submission and
time checking. The estimate uses the slowest remaining parallel check. It is
omitted while jobs are waiting, when history is insufficient or when a running
check is already past its median.

If the new watcher starts before the old one has ended, the newer one speaks for the queue
report and the others from then on. The old one can still land what it was checking, but
what it says about the queue, the stages and promotions is no longer written down, and it
doesn't quarantine or revert anything. If the newer one says nothing for three minutes, the
older one goes on. This goes by when each of them started, so their clocks have to agree.

### Landing a stack together

Open a pull request for each branch, each into the one below it, and run these commands from the
top branch. Leave the individual branches out of the TRIB queue.

```sh
trib land --stack --dry-run
trib land --stack
```

This runs the [adapter for stacks](adapters.md#landing-a-whole-stack) on your machine, so install
it there: `trib-stacks-stackit` for `stacks: stackit`, or `trib-stacks-github` for `forge: github`
without one for stacks.

**With GitHub alone**, for its own stacks and for pull requests chained by hand:

- Every pull request has to be approved first. `--dry-run` lists what is missing.
- trib then takes the stack apart on GitHub, points each pull request at main, and lands the top one,
  so GitHub shows all of them as merged. It uses your sign-in with `gh`.
- If the work is handed back, trib makes the stack again. `--abort` does the same before it lands.
- After `-wait` or `-no-wait`, run the same command again in the same clone to go on.

**With Stackit** 0.32 or later, submit the member PRs with it first. The rest of this section is
about that.

The preview lists the PRs without opening one. Before preparing anything, the
client needs a live worker running with `-land` and a forge adapter.
Stackit prepares a consolidation PR on the submitting machine. TRIB checks
and lands its pinned head as one request. Only TRIB pushes to main.

Approve **the consolidation PR or every member PR** at the exact commits
shown. A draft or request for changes on any of them blocks both paths.
TRIB checks the merge tree, member heads, bases and reviews again before
landing. A changed member requires a new preparation.

The page groups matching member branches under the queued consolidation.
Expand it for the individual links and approvals, or search for a member PR.
In `trib status -json`, the request's `stack.approval` is `pending`,
`consolidated` or `individual`. If the member tips or forge records no longer
match, the individual branches reappear.

After a timeout or `-no-wait`, run `trib land --stack --resume 27` from any
Stackit-enabled clone with the same GitHub origin, using your consolidation
PR number. The adapter reads back what is in that PR, and TRIB checks it, follows an existing
request, and finalizes after landing. It never resubmits withdrawn work.
Alternatively, run `trib land --stack` again on the same
branch in the same clone. It resumes the request or asks Stackit to finalize
the landed PR and clean up. Retry the same command if cleanup fails. To
withdraw before landing, use `trib land --stack --abort` from that branch.
Check `trib status` if a worker was already finishing the landing.

### Landing each branch separately

Submit each branch of a stack with `trib land`. When the queue can see
both requests, it tests them in the same run, so a stack that passes lands in one go, each
branch with a merge of its own and the parent first. If the checks fail, trib works its
way up from the bottom: a child never lands without its parent, and waits while that is
handed back or needs an approval. If a parent is handed back, fix it and resubmit it.

As with any work that lands together, only the end result is tested. So a parent that would
fail by itself can land if its child, in the same run, repairs it.

If you rewrite or remove a parent that the worker saw in a waiting child,
the child stays held while it includes the superseded commit. Restack the
child and submit its new tip. In `trib status -json`, `blockedBy` names the
parent and `restack: true` flags this case.

In `trib status` and the dashboard, expand or read the branch details to see
where a parent relationship came from and which commits recorded passing checks.
For held work, follow the suggested next step. It can point several levels down
a stack to the branch that needs submission, repair or approval.

In `trib status -json`, `onSource` identifies the source of `on` (Git ancestry
or the adapter name). For work with file changes, `evidence` maps first-stage
checks to commit IDs and `unproven` lists checks without matching evidence.
These describe the branch tip. The worker checks the actual merge separately
and can reuse evidence if the inputs still match. A request's `next` gives
recovery guidance when available. A branch has one if its pull request is approved
but not queued.

A configured stacks adapter can identify an unsubmitted parent, even after a
rewrite. Submit that parent too. Without an adapter, Git ancestry only orders
requests the worker sees together. So `trib land` stops if a branch below, pushed or
only in your clone, isn't handed over, and names it. Submit parents first, or add
`-with-below` to land them with the top. Use your stacking
tool to restack, then resubmit changed tips. See [ADAPTERS.md](adapters.md).

Anyone who can push a branch can land it. To have a person look at some of the work first,
see below.

### Asking for a person's approval

In this sample dashboard, two changes depend on pull request #32. The
index can land while the search box waits for approval.

[![TRIB shows the four search branches and the two changes waiting on review #32](assets/demos/review.png)](assets/demos/review.png)

For GitHub, you can let the watcher submit approved pull requests. Set
`adapters.forge: github` in the project and set `TRIB_ADAPTER_GITHUB_SUBMIT`
on the watcher to `label` for pull requests with the `trib:land` label, or
`approved` for every eligible pull request. Leave it unset for manual submission.
Both modes require approval under the rules below. Only enable this on a watcher
and GitHub adapter that understand automatic submission, after retiring older
watchers. It applies to every project using that adapter in the process.

The pull request must come from this repository, target the landing branch
directly, be ready for review and be outside a GitHub stack. The watcher queues
the exact tip. It checks the pull request again before pushing. Removing the
label in label mode, closing the pull request or marking it draft withdraws the
automatic request. A new head needs a matching review. A failed check leaves
the request handed back until a fix is pushed or you withdraw and resubmit.
Manual requests still follow the ordinary approval rules.

**From a comment.** With `adapters.forge: github`, people can also do this on the pull request
itself, without any setting. Each goes on a line of its own, and `/trib land` does the same as
`@trib-bot land`:

| Comment | What it does |
|---|---|
| `@trib-bot land` | Approves these commits and queues them. The author can say it too. |
| `@trib-bot cancel` | Takes the work out of the queue, even while its checks run and whoever queued it. An approval stays, but doesn't queue it again until somebody says `land` or approves once more. |
| `@trib-bot retry` | Queues the same commits again after they were handed back. `land` does that as well. |

Only people who can push to the repository count, and only accounts of people. `land` approves
what was on the branch when it was said, so newer commits need another one. Editing a comment
doesn't change when it was said. Comments are read when trib next asks GitHub, which with a
[webhook](monitoring.md#watching-from-a-server) is within seconds.

`@trib-bot` is only a name. Whoever has it on GitHub is told about each comment, so
`/trib` is the safe way to say it in public. To use a name of your own, such as your GitHub App's,
set `TRIB_ADAPTER_GITHUB_BOT` on the watcher.

If approved work isn't queued, `trib status` and the dashboard say why and what to do.
That can be `trib land`, changing the pull request's base, or waiting for the watcher.

**Seeing it on GitHub.** Run the watcher with `-land -forge-status https://your-dashboard.example`,
and each open pull request gets a check called `trib` that says where it stands: that it waits for
an approval, how many are before it in line, how many of its checks have passed, why it was handed
back, or which commit it landed as. If an agent or a person already ran checks with
`trib commit`, it says so before the work is queued, with who ran each one. That is what the
commits say, by the same rules as when landing: a pass only counts for the files it was for. The
check has the comments that make sense then, and a link to the dashboard. Use one without secrets, since everybody who sees the repository sees it.

Only a GitHub App may write checks, so give it read and write access to `checks`. With another login
that may write commit statuses, trib uses one of those, `TRIB / main`. If it may do neither, trib
says so in its log and tries again every 10 minutes. Work lands all the same. The check is
only green once the work has landed, so a rule on `main` that requires it needs an exception
for trib's own push. In the image, set `TRIB_FORGE_STATUS` to the address.

trib can hold work until a person has approved its pull request. That takes an adapter for
your forge, and the first one is for GitHub:

```yaml
adapters:
  forge: github
approval: [deploy, "db/migrations"]   # optional
```

- **Opening a pull request asks for an approval.** With manual submission, open the pull
  request before running `trib land`. The queue holds the work until someone approves.
  With automatic submission, the watcher queues eligible pull requests after approval.
- **Work without a pull request just lands**, unless it changes one of the files that
  `approval` lists. Those always take one, and so does `trib.yaml` itself. The patterns work
  like `files` above, so `["**"]` means everything. What counts is the list on main, not the
  one on the branch.

An approval is for one commit. If anything changes after that, the work needs another one.
Handing it over doesn't count as a change. If someone asks for changes, the work is
handed back until they approve or withdraw that, and a draft waits until it is ready.

When the work lands, trib writes down which pull request it came from and who approved it. The page
shows both in the history, `trib events` says them, and `trib status -json` has them as `pulls` of
the commit. They are in the `Trib-Pull` trailer of the landing, so `git log` has them too:

```
Trib-Pull: 32 by=kim approved=ann url=https://github.com/acme/shop/pull/32
```

If the author approved it without anybody else, the page says so. Work without a `Trib-Pull`
trailer had no pull request, or an older trib landed it.

**Closing a pull request without merging it stops the work**, even while its checks run. It is
handed back, and so is other work that includes its commits, until you reopen it or somebody
opens another one. Only a branch that was rewritten without those commits counts as new work.

Work that includes the branch of another pull request waits for that approval too. A
stacked pull request has to go into main by the time it lands. trib says so when that is
all that is missing: a forge can't show it as merged otherwise.

If trib can't reach the forge, work it already knew about carries on as before. Newer work
waits, because someone may want to look at it. That includes a token that expired. If it can't
be replaced soon, take `forge` out of `trib.yaml` with a push to main or your forge's merge
button, since that change would wait in the queue as well. See [ADAPTERS.md](adapters.md#forge) for what
GitHub needs, and for how to approve a pull request that your agent opened as you.
