# Events

TRIB records what it observes on a target branch. Use the events to follow a change,
explain a retry or find out what reached production. See [Seeing what's happening](doc/src/monitoring.md#seeing-whats-happening)
for the page and commands.

## Follow one change

- **Work** lives on a branch. Its name can be used again.
- **A landing** begins each time somebody hands work over. Follow `landing` across retries,
  even if the same branch or commit is handed over again later.
- **A run** tries to land one or more pieces of work together. Join `run` to `run-started`.
  The entries at the same position in `branches`, `commits` and `landings` belong together.
  A split points back via `from`. A run using earlier passes names those runs in `checked`.
- **A check** can start more than once. Look at `try` within a run or a stage and commit.
  For a stage checking the same commit again, `stage_attempt` identifies a particular start.
- **A promotion** has its own `id`. Follow it to see whether the commit reached the environment.
  Landing on main and running in production are separate outcomes.

On the page, **Activity** collects the steps of each landing. **Problems** keeps groups
that need attention or had trouble, including recoveries. It filters the events loaded so
far. Use **Show older** to include earlier history. **All events** shows each public
event separately. Open a landing for its runs and commit. Its total starts at handover.
The wait shown in its details ends when the first run begins. Run time includes earlier
runs whose checks were used. Checks can overlap, so adding their durations can overcount.

## Read the stream

```sh
trib events                         # last 50, oldest first
trib events -work feat/totals        # events naming this branch
trib events -stage soak -failed -since 2h
trib events -run c0e2b8b19b51
trib events -follow -json -n 5000   # one JSON object per line, and new ones as they come
```

```json
{"n":13608,"time":"2026-12-25T23:36:32.145Z","kind":"work-landed","branch":"feat/totals","commit":"7e5ac28a…","title":"Round totals","by":"Dana","seconds":84.528,"among":1,"landing":"5d0c1f…","run":"c0e2b8b19b51","base":"d95b5b52…"}
```

- `trib watch` and `trib run` write them, in batches of commits under `refs/trib/events/<branch>`.
  They need a remote. A public event keeps its number and contents while it is retained.
- At least the last 5,000 public events are kept once that many have occurred. A history can begin mid-run.
- An empty optional field is left out. Treat missing optional fields as empty.
  Ignore unfamiliar kinds and fields.
- Older events lack fields that came later.

Filters combine. The CLI matches exact field values before applying `-n`, and keeps filtering
with `-follow`. Use `-kind`, `-by`, `-reason` or `-landing` too. A batch names all its branches
and landings at the start. Use its run ID for the checks shared by the batch.

In the page’s search box, try `stage:soak kind:check-failed`, `branch:feat/totals`,
`reason:lost-worker`, `by:dana`, `check:format`, `worker:worker-7`, `run:c0e2b8b19b51`,
`landing:5d0c1f` (use the full ID) or `n:13608`. Field searches ignore case. To share
one event, copy the address after searching by its number.

Every event has `n`, `time` and `kind`. The tables below list possible additional fields.
Order by `n` within one target branch. Several events can have the same timestamp.
The CLI prints local time in plain text and UTC in JSON. It starts with the last `-n`
matches and then prints all new matches with `-follow`. Use `-n 0 -follow` for only new events.

**Public events and stored records differ.** The CLI, including `-json`, and the page
omit `noted` records and remove `changes`, `writers` and `known`. Gaps in `n` are normal.
The page adds display text and grouping information and lists the newest events first.
A watcher that was offline can observe a changed branch when it returns. It cannot
reconstruct every intermediate check. Read [What an event changes](#what-an-event-changes)
for the internal storage format.

## Worked examples

These are abbreviated JSON lines, oldest first. IDs are shortened and unrelated fields,
including timestamps, are omitted. The [full example](#read-the-stream) shows the envelope.

### Work lands on the first run

Follow `a` from the submitted tip `abc` to the merge `def`. Of the 42 seconds from
handover to landing, the test took 30 seconds. The rest includes waiting and merging.

```jsonl
{"kind":"work-handed-over","branch":"cart","commit":"abc","landing":"a"}
{"kind":"run-started","run":"r1","branches":["cart"],"commits":["abc"],"landings":["a"]}
{"kind":"work-checking","branch":"cart","landing":"a","run":"r1"}
{"kind":"check-started","run":"r1","check":"test","try":1}
{"kind":"check-passed","run":"r1","check":"test","try":1,"seconds":30}
{"kind":"work-landed","branch":"cart","landing":"a","run":"r1","commit":"def","seconds":42}
```

### A failed batch splits

The first failure belongs to the batch. Only the second landing comes back.

```jsonl
{"kind":"work-handed-over","branch":"cart","landing":"a"}
{"kind":"work-handed-over","branch":"stock","landing":"b"}
{"kind":"run-started","run":"r1","branches":["cart","stock"],"commits":["abc","bbb"],"landings":["a","b"]}
{"kind":"check-failed","run":"r1","check":"test"}
{"kind":"run-ended","run":"r1","state":"split","checks":["test"]}
{"kind":"run-started","run":"r2","from":"r1","branches":["cart"],"commits":["abc"],"landings":["a"]}
{"kind":"check-passed","run":"r2","check":"test"}
{"kind":"work-landed","landing":"a","run":"r2","branch":"cart","commit":"def"}
{"kind":"run-started","run":"r3","from":"r1","branches":["stock"],"commits":["bbb"],"landings":["b"]}
{"kind":"check-failed","run":"r3","check":"test"}
{"kind":"run-ended","run":"r3","state":"failed","checks":["test"]}
{"kind":"work-returned","landing":"b","branch":"stock","run":"r3","reason":"check-failed"}
```

### A worker goes quiet

The stage continues on another worker. The interruption says nothing about whether
the code passed. The second try answers that question.

```jsonl
{"n":80,"kind":"stage-checking","stage":"soak","commit":"def","stage_attempt":80}
{"kind":"check-started","stage":"soak","commit":"def","stage_attempt":80,"check":"test","try":1,"worker":"w1"}
{"kind":"check-interrupted","stage":"soak","commit":"def","stage_attempt":80,"check":"test","try":1,"worker":"w1","reason":"lost-worker"}
{"kind":"check-started","stage":"soak","commit":"def","stage_attempt":80,"check":"test","try":2,"worker":"w2","automatic":true}
{"kind":"check-passed","stage":"soak","commit":"def","stage_attempt":80,"check":"test","try":2,"worker":"w2"}
{"kind":"stage-passed","stage":"soak","commit":"def","stage_attempt":80}
```

### A second promotion succeeds

Both requests target the same commit. Their IDs distinguish the failure from the recovery.

```jsonl
{"kind":"promotion-changed","stage":"production","id":"p1","commit":"def","state":"deploying"}
{"kind":"promotion-changed","stage":"production","id":"p1","commit":"def","state":"failed","why":"deployment timed out"}
{"kind":"promotion-changed","stage":"production","id":"p2","commit":"def","state":"deploying"}
{"kind":"environment-changed","stage":"production","commit":"def"}
{"kind":"promotion-changed","stage":"production","id":"p2","commit":"def","state":"done"}
```

## Work on its way

The commit is the newest one on the work's branch.

| Kind | When | Fields |
|---|---|---|
| `work-started` | Work was announced with `trib start`. | `branch`, `commit`, `title`, `by`, `actor`, `agent` |
| `work-pushed` | A branch has a new commit that isn't handed over. | `branch`, `commit`, `title`, `by` |
| `work-handed-over` | Somebody asked to land it. This begins a landing. | `branch`, `commit`, `title`, `by`, `actor`, `agent`, `id`, `landing` |
| `work-checking` | A run with this work began, once for each piece of work in it. | `branch`, `commit`, `title`, `by`, `landing`, `among`, `run`, `from`, `base` |
| `work-held` | It has to wait, for example for an approval or for a second try. Another reason is another event. | `branch`, `commit`, `title`, `by`, `landing`, `why`, `reason`, `checks`, `files`, `run`, `state` |
| `work-released` | It no longer has to wait, and is back in line. | `branch`, `commit`, `title`, `by`, `landing`, `automatic` |
| `work-returned` | It was handed back, so somebody has to change it. This ends its landing, unless it came back for a review and somebody approves it after all. Then `work-released` goes on with it. | `branch`, `commit`, `title`, `by`, `landing`, `why`, `reason`, `checks`, `files`, `run` |
| `work-prioritized` | Somebody put it before all other work, with `trib prioritize`. | `branch`, `title`, `by`, `actor`, `why`, `landing` |
| `work-withdrawn` | Its landing ended without an answer, because the work was handed over again or its branch changed. `why` says which. | `branch`, `commit`, `landing`, `why`, `reason` |
| `work-dropped` | Somebody gave it up, with `trib drop`. This ends its landing, if it was on one. | `branch`, `commit`, `title`, `by`, `actor`, `agent`, `landing` |
| `work-gone` | Its branch was deleted, or the target has all of it. `why` says which. This ends its landing, if it was on one. | `branch`, `commit`, `why`, `reason`, `landing` |

## Landing runs

A run is one go at landing some work: it is put on top of the branch, checked once, and then it lands
or it doesn't.

| Kind | When | Fields |
|---|---|---|
| `run-started` | A run began. `branches`, `commits` and `landings` have all of its work, in the same order. `title` and `by` are of the first. | `title`, `by`, `among`, `branches`, `commits`, `landings`, `run`, `from`, `base`, `checked`, `automatic` |
| `run-ended` | A run ended without landing anything itself. `state` says how, and `checks` what failed. The work named is the first in it. | `branch`, `commit`, `title`, `by`, `landing`, `among`, `run`, `from`, `base`, `checks`, `state`, `why`, `reason` |

A run that lands its work has `work-landed` or `hotfix-landed` instead of `run-ended`.

## Pull requests

These need an [adapter for the forge](doc/src/landing.md#asking-for-a-persons-approval).

| Kind | When | Fields |
|---|---|---|
| `pull-opened` | A pull request was opened for a branch. | `branch`, `title`, `id`, `url` |
| `pull-reviewed` | Somebody approved it or asked for changes, as `state` says. `commit` is what they looked at. | `branch`, `commit`, `title`, `by`, `actor`, `id`, `url`, `state` |
| `pull-closed` | It was closed or merged, as `state` says if that is known. | `branch`, `title`, `id`, `url`, `state` |

## The branch itself

| Kind | When | Fields |
|---|---|---|
| `work-landed` | Work landed, once for each piece. `commit` is the merge on the branch, and `seconds` how long it took from being handed over. | `branch`, `commit`, `title`, `by`, `landing`, `seconds`, `among`, `run`, `base`, `pulls` |
| `commit-pushed` | Somebody pushed a commit without trib. | `commit`, `title`, `by` |
| `commit-reverted` | `commit` took back the one in `commits`. | `commit`, `title`, `by`, `commits` |
| `commits-quarantined` | `commit` set those in `commits` aside, since one of them broke the branch. | `commit`, `title`, `by`, `commits` |
| `commits-put-back` | `commit` brought those in `commits` back. | `commit`, `title`, `by`, `commits` |
| `quarantine-ended` | All was decided about the quarantine that `commit` began. `commits` has those that stay out. | `commit`, `commits` |
| `line-stopped` | Nothing lands for now, because `checks` fail on `commit`, which passed before. | `commit`, `checks`, `why` |
| `line-started` | Work can land again after that. | |
| `queue-paused` | Somebody paused the queue with `trib pause`. `state` says what. | `by`, `actor`, `state`, `why` |
| `queue-resumed` | Somebody resumed it, or the pause ended. | `by`, `actor`, `state`, `why` |
| `landing-stuck` | `trib watch` can't land anything, for the error in `why`. | `why` |
| `landing-unstuck` | It can again. | |
| `branches-deleted` | trib deleted branches some time after they landed. `commits` has where each was, in the same order. | `branches`, `commits`, `automatic` |

## Checks

A check is for a landing run or for a stage. On a run, `landing`, `branch` and `title`
identify the first piece of work. The check applies to everyone listed in the corresponding
`run-started` event. On a stage, `commit` identifies what the stage checks and
`stage_attempt` distinguishes repeated attempts on that commit.

| Kind | When | Fields |
|---|---|---|
| `check-started` | It began to run. `why` says why an earlier pass didn't count, if trib knows. | `stage`, `check`, `commit`, `branch`, `title`, `among`, `run`, `try`, `why`, `landing`, `stage_attempt`, `worker`, `automatic` |
| `check-passed` | It ran and passed. | `stage`, `check`, `commit`, `branch`, `title`, `among`, `run`, `try`, `why`, `seconds`, `memory`, `muted`, `landing`, `stage_attempt`, `worker` |
| `check-failed` | It ran and failed. | `stage`, `check`, `commit`, `branch`, `title`, `among`, `run`, `try`, `why`, `seconds`, `memory`, `tests`, `landing`, `stage_attempt`, `worker` |
| `check-skipped` | It didn't have to run, since it passed on the same files before. | `stage`, `check`, `commit`, `branch`, `title`, `among`, `run`, `why`, `evidence`, `landing`, `stage_attempt` |
| `check-interrupted` | It lost its worker or made way for something more urgent. It starts again. | `stage`, `check`, `commit`, `branch`, `title`, `among`, `run`, `try`, `why`, `reason`, `seconds`, `worker`, `landing`, `stage_attempt` |
| `check-stopped` | It was stopped and doesn't go on, for example because another check failed. | `stage`, `check`, `commit`, `branch`, `title`, `among`, `run`, `try`, `why`, `reason`, `seconds`, `landing`, `stage_attempt`, `worker` |

Every `check-started` is followed by one of the others, unless the watcher was killed.

## Stages, environments and promotions

| Kind | When | Fields |
|---|---|---|
| `stage-checking` | A stage began to check a commit. | `stage`, `commit`, `stage_attempt` |
| `stage-passed` | A commit passed the stage, and its tag moved there. | `stage`, `commit`, `stage_attempt` |
| `stage-failed` | A commit failed `checks`. | `stage`, `commit`, `checks`, `stage_attempt` |
| `stage-stuck` | The stage can't be checked, for the error in `why`. That says nothing about the commit. | `stage`, `commit`, `why`, `stage_attempt` |
| `stage-unstuck` | It can be checked again. | `stage`, `commit`, `stage_attempt` |
| `evidence-disproved` | `check` had passed on `commit`, but fails there when it runs from nothing, so that pass no longer counts. | `stage`, `check`, `commit` |
| `search-started` | trib began to look for the commit that broke `check`, among so many. | `stage`, `check`, `among` |
| `search-answered` | It is done. `why` has the answer, and `commits` the one to blame if it found one. | `stage`, `check`, `among`, `why`, `commits` |
| `environment-changed` | The stage's environment runs another commit now. | `stage`, `commit` |
| `promotion-changed` | A promotion began, ended or was refused, as `state` says. | `stage`, `commit`, `id`, `by`, `actor`, `state`, `why`, `url` |
| `hotfix-landed` | A hotfix landed on the stage's hotfix branch, so it can be promoted. `checks` has those that it skipped, and `why` the reason. | `stage`, `commit`, `branch`, `title`, `by`, `checks`, `why`, `run`, `base`, `landing` |

## The watcher

| Kind | When | Fields |
|---|---|---|
| `settings-skipped` | `trib watch` is too old for settings in `trib.yaml`, and goes on without them. | `stage`, `why` |
| `settings-known` | It knows all of them again. `why` has the names it didn't know. | `stage`, `why` |
| `noted` | Internal record of a report update, writer change or snapshot. | `known` |

## Fields

| Field | Type | What it says |
|---|---|---|
| `n` | number | Its place among the branch's events. Later ones have higher numbers. |
| `time` | time | When it happened, in UTC. |
| `kind` | text | What happened, one of those above. |
| `branch` | text | The branch with the work it is about. |
| `commit` | text | The commit it is about, by its full id. |
| `title` | text | What the work or the commit is called. |
| `by` | text | For events about work or a commit, its author, by the commit. For reviews, promotions, pauses and priorities, who did that. |
| `actor` | text | Who did what the event says: whom their agent said it works for, or else the name that git has for them. It is missing where trib can't tell, such as for `work-pushed`. |
| `agent` | object | The coding agent that did it for them, with its `name` and, if it says that, its `session`. |
| `stage` | text | The stage in `trib.yaml`. For a check of a landing run, the stage that work has to pass to land. |
| `check` | text | The check's name in `trib.yaml`. |
| `checks` | list of text | Several of those. Mostly the ones that failed. |
| `files` | list of text | The files that work conflicts in, for the reason `conflict`. Events of older versions of trib only have them in `why`. |
| `tests` | list of text | The tests that failed in a check, if it [reports them](doc/src/setup.md#naming-the-tests-that-failed). |
| `muted` | list of text | The tests that failed in a check that passed, because they are [muted](doc/src/setup.md#muting-a-test-that-fails-at-random). |
| `evidence` | text | The commit that proves a skipped check. Without it, the check passed on the same files, but no commit says so yet. |
| `why` | text | The reason, in words for people. Don't let a program depend on the wording. |
| `reason` | text | The same in one word, for programs, see [below](#reasons). |
| `worker` | text | The worker assigned to this try, when the backend reports it. |
| `stage_attempt` | number | The `n` of the latest `stage-checking` for this stage and commit. A new start has a new number, even for the same commit. Absent if no start is known. |
| `automatic` | boolean | TRIB started a run, retried a check, released held work or cleaned up branches on its own. Absence says nothing about who decided. |
| `seconds` | number | Elapsed seconds for a check try, or total time since handover for `work-landed`. |
| `try` | number | How often the check has started, this time included, for that run or for that stage and commit. |
| `memory` | number | The most memory that a check needed, in bytes. Only known on Linux. |
| `among` | number | How many pieces of work are in the run, or how many commits a search looks at. |
| `commits` | list of text | Other commits that it deals with. |
| `branches` | list of text | Other branches that it deals with. |
| `id` | text | The pull request's number, or the id of a promotion or of a request to land. |
| `state` | text | How things are now, see [below](#states). |
| `url` | text | The page of the pull request or of the deployment. |
| `pulls` | list | The pull requests that landed work came from. Each has a `number`, and if known a `url`, who opened it as `by`, and who `approved` what landed. |
| `landing` | text | The landing that the work is on: all from being handed over once until it lands, comes back or is withdrawn. |
| `landings` | list of text | Those of all the work in a run. |
| `run` | text | The landing run that it was a step of. The `Trib-Landed` trailer has it too. |
| `checked` | list of text | The runs in which this run's work passed before, so that this one can land it. They have the checks. |
| `from` | text | The run that failed and was split into this one and others. |
| `base` | text | The commit that a run put its work on. |
| `changes` | object | What it changed in trib's reports, see [below](#what-an-event-changes). |
| `writers` | object | Which `trib watch` speaks for a report from then on, as `id` and `began`, by the report's name. |
| `known` | object | What the events before had said about branches, tags and promotions. Only where older events were removed. |

## States

| Kind | `state` | Meaning |
|---|---|---|
| `run-ended` | `passed` | Its checks passed beside another landing. Its work lands in a later run, which has this one in `checked`. |
| | `split` | It failed with several pieces of work, so it was split to find out which is to blame. |
| | `failed` | It failed with a single piece of work. |
| | `stopped` | Its checks fail without the work too, so the line stopped. |
| | `postponed` | It has to be tried again. |
| | `interrupted` | trib had to stop, or couldn't go on. |
| `work-held` | `aside` | trib got no answer about it, and other work goes on. Other held work has no state. |
| `queue-paused`, `queue-resumed` | `landing` | About landing work. |
| | `new` | About handing over new work. |
| `pull-reviewed` | `approved` | They approved it. |
| | `sent back` | They asked for changes. |
| `pull-closed` | `merged`, `closed` | What became of it. |
| `promotion-changed` | `deploying` | The environment is being brought to the commit. |
| | `done` | It runs there. |
| | `failed` | It didn't get there. |
| | `refused` | trib didn't begin with it. |

## Reasons

`why` has the details. New reasons can come.

Work waits, and a person has to do something:

| Reason | Meaning |
|---|---|
| `needs-approval` | Its pull request needs an approval, or another one since it changed. The project's `risk` hook can ask for one too. |
| `draft` | Its pull request is still a draft. |
| `locked` | Somebody locked its branch in the tool for stacks, such as with `stackit lock`. |
| `needs-pull-request` | It changes files that need an approval, or the `risk` hook asks for one, and it has no pull request. |
| `changes-requested` | Somebody asked for changes. The work comes back for that. |
| `pull-request-closed` | Its pull request was closed without merging. The work comes back for that. |
| `pull-request-base` | Its pull request goes into another branch. |
| `newer-commits` | Its branch has newer commits, and the pull request is about those too. |
| `stack-changed` | The stack isn't as it was when it was handed over. |
| `branch-not-handed-over` | It builds on a branch that nobody handed over. |
| `branch-came-back` | It builds on a branch that was handed back. |
| `needs-restack` | It still has old commits of the branch below it. |
| `paused` | Somebody paused handing over work. |

Work waits for something that ends by itself:

| Reason | Meaning |
|---|---|
| `pull-request-unknown` | The forge didn't answer about its pull request. |
| `branch-lands-first` | It builds on a branch that lands first. |
| `makes-way` | It conflicts with work that somebody put first. |
| `making-sure` | It failed, and trib finds out whether it is to blame. |
| `no-answer` | trib tried it several times and couldn't tell. In the end it comes back for that. |
| `quarantine` | It builds on commits in quarantine. It comes back if those stay out. |
| `risk-unknown` | The project requires an answer of its `risk` hook, and there is none yet, or the hook asks for a check that main doesn't have. |

Work came back:

| Reason | Meaning |
|---|---|
| `conflict` | It conflicts with the branch. |
| `check-failed` | Its checks failed. For `check-stopped`, another check failed. |
| `branch-broken` | The checks fail without this work too. |
| `config` | trib can't work with the `trib.yaml` that it brings. |
| `hotfix-rules` | It is a hotfix that lacks something that the stage asks for. |

A landing ended without an answer, or a branch is gone:

| Reason | Meaning |
|---|---|
| `handed-over-again` | The work was handed over again. |
| `branch-changed` | The branch no longer has what was handed over. |
| `branch-deleted` | The branch was deleted. |
| `already-there` | The target has all of it, though trib didn't land it. |
| `taken-back` | Only the request to land it was removed. |

A run was postponed or interrupted. It can also reuse `paused`, `made-way`, `making-sure`,
`no-answer`, `branch-broken` and `run-stopped`.

| Reason | Meaning |
|---|---|
| `base-changed` | The branch or the work under this run changed before it could land. |
| `verify-base` | TRIB has to check the base commit before deciding what failed. |
| `run-error` | An error prevented TRIB from finishing the run. |

A check didn't get to its end:

| Reason | Meaning |
|---|---|
| `lost-worker` | Its worker went quiet, stopped or couldn't run it. |
| `made-way` | Something more urgent went first. |
| `run-ended` | The run that it was for is over. |
| `stage-moved` | The stage went on to another commit. |
| `run-stopped` | trib had to stop it. |

## What an event changes

This section applies to records in Git. Compaction preserves the public events and writes
a snapshot of the reports in a new `noted` record. Earlier report edits can disappear.

TRIB's reports, such as the state of the queue, are the sum of what the events changed. `changes` has
that for each report, by its ref without `refs/trib/`, such as `queue/main` or `live/fast`. Each is a list
of edits to the report's JSON:

| In an edit | What it says |
|---|---|
| `at` | The names of fields and places in lists that lead to it. Without that, it is the whole report. |
| `to` | What is there now. |
| `gone` | `true` if nothing is there any more. |
| `splice` | For a part of a list: from place `from`, `cut` entries went away and those in `add` came. |

To know how things are, read the reports or use `trib status -json` instead of adding these up.
