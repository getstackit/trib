# Recover from failures

## A branch came back

`trib explain` says why, with the output and how to reproduce it, from any clone:

```
$ trib explain -only add-a-report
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

Without `-only` it covers everything that is broken now. `-json` is for tools: `breaks` is empty if all is well. On the page,
the same is under **Handed back**.

To hand a failure to an agent, use `trib explain -compact -only add-a-report`. It prints a JSON array, empty if nothing
matches. Each object has `version: 1` and fits in 2 KiB. Match returned work by `request`, since the same commit can come back
twice. `owner`, `agent` and `session` identify who made it when known. If `truncated` is true, use `-json` in place of
`-compact` for the full account. Review reproduction commands before running them.

[![TestStock got 3 instead of 4 on stock/api. A separate branch conflicts in checkout/basket.go.](assets/demos/failure.png)](assets/demos/failure.png)

## Sharing repairs

Run `trib failures` to see who is fixing work that came back. Each handover gets its own claim. The submitter has the
first 30 minutes, identified by agent and session if known, otherwise by person or Git name. Use a distinct `-by` name
if you share a login. Claims are public and rely on everyone using their own name and keeping their clocks in sync.

- `trib claim -next` takes one available check failure or merge conflict. Exit 1 means there was no match.
- `trib claim -for 1h feature/login` takes a particular repair or renews your claim for up to 24 hours.
- `trib release feature/login` lets someone else take it now. Use the same `-by` name if you gave one.

Add `-json` for the request and its `repair` fields. Check the request ID before starting a fix. After a network error,
look at `trib failures` again before making changes. Expiry leaves all work in place. A claim coordinates who investigates.
It grants no permission to rewrite a branch or skip review. Hand a fix over with `trib land` as usual.

## A check broke on main

trib searches the commits since the last pass for the one that broke it, and `trib status` and the page name it. Before it
blames one, it runs the check again on that commit and the one before, to rule out a flaky check. If it finds nobody to
blame, it tries again after 5 minutes, and then less and less often.

What happens next is up to you, unless you let trib take the commit out again:

| Flag for `trib watch -land` | What trib does |
|---|---|
| `-revert` | Reverts the commit that broke it, ahead of the queue. Nothing lands until that has |
| `-quarantine` | Takes out everything that could have broken it, so that work can land again at once, and then puts the good commits back |

trib can't know whether undoing a commit is safe, for example after it changed a database. If that matters on your branch,
leave both off. Neither does anything about a stage with an `environment`.

### Reverting

trib first checks that main passes without the commit. It leaves it to you if the revert conflicts with something newer, if
the check fails either way, or if the commit is itself a revert by trib. It never reverts the same commit twice.

### Quarantining

Good commits can be missing from main for a few minutes. Work that needs one of them is held until it is back. Commits that broke
the check stay out, and `trib status` says which. trib only does this while work is waiting to land, after a failure in the
first stage, and with at most 32 unverified commits.

### Bringing work back

Fix it on its branch and run `trib land`. Git counts the work as merged already, so trib stops and prints the commands that
put it back first.

## When the environment breaks

If a full disk or a dead service makes every commit fail, no work is to blame. Before trib hands work back or takes a commit
out, it runs the failed check on a commit that passed before. If that fails too, twice, the line stops:

```
$ trib status
queue: 3 waiting to land
  the line is stopped: test now fails on 5db743e8, which passed before, so the cause is probably outside the repository
  stopped for 40s; it starts again by itself once that passes, next try at 14:02:10
```

Work stays queued, and nothing is handed back. trib tries again after 10 seconds and then less often, up to every 5 minutes.
If it takes a change to the repository to fix it, hand that over as usual. trib tries it once and lands it if it passes.

A check that notices such a problem itself can [say so](checks.md#checks-that-couldnt-tell).
