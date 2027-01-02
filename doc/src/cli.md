# CLI reference

Use [`trib check`](cli/branches.md#trib-check) to test staged changes, [`trib commit`](cli/branches.md#trib-commit)
to save them with the results and [`trib land`](cli/branches.md#trib-land) to put the branch in the queue.
New to TRIB? [Try one check without a remote](quickstart.md).

## Find a command

| I want to | Commands |
| --- | --- |
| Set up a repository | [`init`](cli/setup.md#trib-init) [`doctor`](cli/setup.md#trib-doctor) [`guard`](cli/setup.md#trib-guard) |
| Set up my tools | [`agent install`](cli/setup.md#trib-agent-install) [`skill`](cli/setup.md#trib-skill) [`version`](cli/setup.md#trib-version) |
| Test an integration | [`adapter check`](cli/setup.md#trib-adapter-check) [`hook risk`](cli/setup.md#trib-hook-risk) |
| Work on a branch | [`start`](cli/branches.md#trib-start) [`conflicts`](cli/branches.md#trib-conflicts) [`check`](cli/branches.md#trib-check) [`commit`](cli/branches.md#trib-commit) |
| Submit or withdraw work | [`land`](cli/branches.md#trib-land) [`reconcile`](cli/branches.md#trib-reconcile) [`drop`](cli/branches.md#trib-drop) |
| See what's happening | [`status`](cli/inspect.md#trib-status) [`tui`](cli/inspect.md#trib-tui) [`events`](cli/inspect.md#trib-events) [`who`](cli/inspect.md#trib-who) |
| Investigate slow or repeated checks | [`evidence`](cli/inspect.md#trib-evidence) [`times`](cli/inspect.md#trib-times) [`tests`](cli/inspect.md#trib-tests) [`bottlenecks`](cli/inspect.md#trib-bottlenecks) |
| Fix returned work | [`explain`](cli/queue.md#trib-explain) [`failures`](cli/queue.md#trib-failures) [`claim`](cli/queue.md#trib-claim) [`release`](cli/queue.md#trib-release) |
| Manage the queue | [`prioritize`](cli/queue.md#trib-prioritize) [`pause`](cli/queue.md#trib-pause) [`resume`](cli/queue.md#trib-resume) [`cleanup`](cli/queue.md#trib-cleanup) |
| Verify commits and land branches | [`run`](cli/services.md#trib-run) [`watch`](cli/services.md#trib-watch) [`work`](cli/services.md#trib-work) |
| Run a server | [`depot`](cli/services.md#trib-depot) [`serve`](cli/services.md#trib-serve) [`host`](cli/services.md#trib-host) [`profile`](cli/services.md#trib-profile) |
| Ship a change | [`promote`](cli/releases.md#trib-promote) [`releases`](cli/releases.md#trib-releases) [`hotfix`](cli/releases.md#trib-hotfix) |
<!-- more commands -->

## Read the syntax

These pages follow `main`. For the flags your installed version accepts, run `trib help` with a command name.

```sh
trib version
trib help land
```

Brackets mark optional arguments. Values in the option tables are examples. Replace names such as `stage` and `branch` with your own.
Put flags before positional arguments, as in `trib releases -n 3 production`. Commands with subcommands show where their flags go.

- **Branch.** The target defaults to `main`. Use `-ref develop` to target `develop`. This leaves your working branch alone.
- **Remote.** TRIB uses `origin` when present. Where available, `-local` keeps reads and tag updates in this repository.
- **Stage.** Checks default to the first stage in `trib.yaml`. `trib watch` follows all stages unless you name one.
- **Time.** Include a unit, as in `-wait 90s` or `-since 2h`.

## Exit statuses

| Code | What happened | What to do |
| --- | --- | --- |
| `0` | The command succeeded. Ordinary `trib land` can return as soon as it queues the branch. | If you need to know whether it landed, use `trib reconcile`. |
| `1` | A check failed, TRIB handed work back or refused a request. | Follow the reason printed. For returned work, run `trib explain`. |
| `2` | TRIB couldn't complete the command. | Check the arguments, configuration or connection named in the error. |
| `3` | The wait ended while work continues. | Repeat `trib commit`, and leave the staged files alone until it is done. After `trib land`, the work is queued and you can go on. |

For a script that needs to know whether a branch **landed**, use `trib land -wait 90s`. To inspect several branches,
read the rows from `trib reconcile -json`. Its exit status tells you whether the query worked.
