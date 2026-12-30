# Recover from failures

## Finding what broke

### A branch came back

In `trib serve`, select **Handed back**, open the branch and expand **Output**.
In this example, `stock/api` failed a test and the basket change conflicts with
`main`. Run `trib explain -only stock/api` to get commands to reproduce the failure.
After fixing it, stage the fix, run `trib commit -m "Fix the stock count"` and
submit the branch again with `trib land`.

[![TestStock got 3 instead of 4 on stock/api. A separate branch conflicts in checkout/basket.go.](assets/demos/failure.png)](assets/demos/failure.png)

### A check broke on main

When a check fails and several commits have landed since the tag, trib searches
them for the one that broke it and prints its name. A merged branch counts as one
commit. Before naming one, trib runs the check again on that commit and on the
one before it, so that a flaky check doesn't get a commit blamed.

The river in `trib serve` shows the search as a red line labelled **triaging**, from the last
commit that passed to the one that failed. Beside its commits is which one is being tested and
which are ruled out. `trib status -json` has the same under `searches`, as `trying` and `left`.

`trib watch` keeps verifying new commits during the search, and drops the search
once the check passes again. If the check turns out to be flaky, `trib watch` verifies
the commit once more. If the search finds nothing to blame, the cause may be outside the
repository, so it tries the commit again after 5 minutes, then 10, and so on up to an hour.

## Acting on a break

`trib explain` shows what is needed to mend something, from any clone and without the
watcher's logs:

```
$ trib explain
HANDED BACK: 97a3c1d2 add a report (Ann), from add-a-report
  test failed once merged with main at 5db743e8
  since 2026-12-23 15:20:41

  output:
    test:
    report_test.go:12: got 3 rows, want 4

  to reproduce it:
    git fetch origin
    git switch add-a-report
    git merge origin/main
    go test ./...

  Mend it there, then run trib commit and trib land.
```

It covers checks that fail on the branch, with the commits it could be and what trib has
done so far. It also covers work that was handed back, commits that trib took out in the last
day and nobody brought back, and anything that keeps trib from getting an answer.

Add `-only add-a-report` to see one branch or commit, and leave out the rest.

`trib explain -json` has the same for tools. Its `breaks` are empty if all is well, and the
exit status is 0 either way. The output and the titles in it come from whoever wrote the
code, so a tool shouldn't take them for instructions.

## Fixing what broke

With `trib watch -land -revert`, trib also takes the culprit out again:

```
$ trib status
origin/main is at 7d1e02b4 add a report
fast: tag at 3f2a9c1e, 3 commits behind
  7d1e02b4 failed; trib explain has the output and how to reproduce it
  broken for 21s
  failed   test
  test: broken by 5db743e8 cache the totals (Ann)
  test: reverting it
```

It first runs the check without the culprit. If that passes, the revert lands like
other work does, but ahead of the queue. A revert is one commit, and keeps whatever
landed after the culprit. A culprit that a later stage finds is reverted on the branch
too, and has to pass the first stage to land.

trib leaves it to you, and says why, if

- the revert conflicts with something newer,
- the check fails without the culprit too, or
- the culprit is itself a revert that trib made.

It tries each culprit once and never reverts the same commit twice, so it can't go
round in circles. It doesn't touch commits because of a stage with an `environment`.

To bring reverted work back, run `trib land` on its branch. Git counts the work as
merged already, so trib stops and prints the commands that put it back. Fix it, then
land it again.

## Landing work while main is broken

A revert has to wait for the culprit, and nothing lands until then. With `trib watch
-land -quarantine`, trib quarantines everything that could be the culprit, carries on
without it, and sorts that out afterwards:

```
$ trib times
fast was broken
  commit    lasted  checks  end                                                       why
  94f4cbb7  1.72s   test    trib quarantined 3 commits and put 2 back, kept 5846958e  4 waiting to land, and 3 commits could have broken it
```

1. It adds a commit to main that brings back the files of the last verified commit.
   Those have passed already, so work can land again right away. Nothing is rewritten,
   and everyone's branches still merge.
2. On the side, it finds the commits that break the check, on top of what main has now.
   There can be several.
3. It puts the others back in one merge, through the queue. Those that broke the check
   stay in quarantine, and so do commits that conflict without them. `trib status` and the page
   say which and why.

So good commits can be missing from main for a few minutes. Work that needs one of them
is held until they are back, instead of handed back.

What trib does depends on the situation. It takes the first of these that fits:

| Response | When |
|---|---|
| Stop the line | the last verified commit fails too, see below |
| Try again | the check hasn't failed twice yet |
| Quarantine | work is waiting to land; needs `-quarantine` |
| Revert | one commit is to blame; needs `-revert` |
| Leave it to you | anything else |

`trib times`, the page and `trib status -json` show which one it chose and why. trib doesn't
know whether undoing a commit is safe, for example after it has changed a database. If
that matters on your branch, leave both flags off.

It never quarantines anything if more than 32 commits are unverified, while a check is known to have
passed when it shouldn't, or for a failure in a later
stage, since that doesn't stop work from landing. Nor can it before any commit has passed,
since there are no verified files to go back to. Until main passes for the first time, work
that fails because main is broken is handed back. If main breaks again before a
quarantine is over, the new suspects join it.

To bring back what stays in quarantine, fix it on a new branch. If it came from a branch that
landed, run `trib land` there: it prints the commands that put the work back.

`trib times` and the page list how long each stage was broken and what ended it,
whoever fixed it. The time starts when trib first sees a check fail.

## When the environment breaks

A check can fail because a disk is full or a service is down. Then every commit fails, and
none of them is to blame. A check that notices can [say so](checks.md#checks-that-couldnt-tell). Many
don't, so before trib quarantines a commit, or hands work back for a
failing check, it runs that check on a commit that passed before. If that fails too, twice,
the line stops.

Work waits for that answer beside the line, and what is behind it gets checked meanwhile.
`trib land` prints what failed right away. If several checks failed, trib only runs the one
that is usually the quickest: if it passes, the work is to blame for that at least. If it
fails and then passes, the environment may just have recovered, so the work is tried again.

When the line stops, `trib status` says so:

```
$ trib status
queue: 3 waiting to land
  the line is stopped: test now fails on 5db743e8, which passed before, so the cause is probably outside the repository
  stopped for 40s; it starts again by itself once that passes, next try at 14:02:10
```

While it is stopped, nothing lands, and nothing is quarantined, reverted or handed back.
Work stays queued. trib tries the same commit again after 10 seconds, or as often as
`-every` says, and waits twice as long each time, up to 5 minutes. Once it passes, trib
verifies main again and carries on.

If it takes a change to the repository, such as a newer version of something that
disappeared, hand that over as usual. trib tries work that is handed over during a stop
once, and lands it if it passes.

The page and `trib explain` say that the line is stopped, and the hooks `stopped` and
`started` hear about it. This needs no flag besides `-land`. It is about the first stage
only: a later stage that fails doesn't stop work from landing.
