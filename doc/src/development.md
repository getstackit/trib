# Developing TRIB

See [AGENTS.md](https://github.com/getstackit/trib/blob/main/AGENTS.md) for the workflow.

## Setting up

Install [mise](https://mise.jdx.dev), then run `mise trust` and `mise install`. In cloud containers without access to mise, run `script/cloud-setup`.
Put `script/cloud-setup --warm` in the environment's setup script, so that sessions start with trib, the tools and Go's cache in place.

Use `script/trib` to run the last passing version. If missing, run `git fetch origin tag confidence/fast --force`.

| Command | Purpose |
| --- | --- |
| `mise tasks` | List tasks |
| `mise run check` | Check your working tree |
| `mise run lint:changed` | Lint changes since `origin/main` |
| `mise run test:engine:2` | Run engine shard 2 of 4 |
| `script/profile-engine` | Time all shards and identify slow tests |
| `mise run soak` | Simulate for 75 seconds |

| Folder | Contents |
| --- | --- |
| `internal/cli` | Commands |
| `internal/engine` | Checks, landing and repository state |
| `internal/server` | Web server |
| `internal/ui` | Dashboard in `web`, projects in `host`, forms in `templates` |
| `doc` | [This site](https://github.com/getstackit/trib/blob/main/doc/README.md) |

To trim Go's shared build cache, run `git config --local trib.goCacheGiB 15`. This affects all projects sharing it.

If you suspect the code that reads Git's files without starting Git, compare with `TRIB_DIRECT_READS=off trib status`.

## Checking engine contracts

Run `mise run proof` to repeat the part of `static-analysis` that checks engine locks and scheduler bounds.
It leaves out the engine's test helpers. To exercise their calls with runtime checks, run
`go test -tags proofcheck ./internal/engine ./internal/engine/scheduler`.
Review new assumptions with `go tool proofreport ./internal/engine ./internal/engine/scheduler`.

## Changing how the page looks

`trib serve` previews components at `/components/`, the dashboard at `/components/whole.html?state=busy` and the project list at
`/page/components/projects.html?state=busy`. Check light and dark modes and phone widths. Append `?check` to see rule violations.

Run `script/trib check page` on staged changes for a reusable pass. For quick JavaScript tests, run `node --test internal/ui/test/*.test.mjs`.

| To add | Put it in |
| --- | --- |
| A part that several views draw | `internal/ui/web/parts/`, with its styles beside it |
| A state of a part | `components/examples/`, with data in `components/samples/`. No test notices a state without an example |
| A view, such as what is behind a dial | `views/`, and a line in `views.js` |
| Other styles | A file in `styles/`, with what a phone or a wide screen needs. In `page.css`, a later file wins |
| What people come to the page for | `components/journeys/`, with the words that answer them |
| A choice | A plain `<select>` in a `pick`. What opens above the page has the class `pop` |

The tests measure contrast, gaps, colors, and what is cut off or touches. These need your eye:

- **Contrast.** What people look for is large, bold or black, and what is said about it is small and gray. Blue is what is queued or
  running, or can be pressed. Words are red only for what is broken now. What failed and is over has a red dot and plain words.
- **Repetition.** A line is a dot, a title, and who and what happened, in every list. Draw it with `parts/line.js`. Work is a dot, and an
  event has an icon that says the same as the words beside it.
- **Alignment.** Dots, text and times are at the same places in every list.
- **Positioning.** What belongs together is closer than what doesn't. The gaps have names in `styles/names.css`.

## Simulating many clients

Simulated clients share a repository with a real `trib watch`. They conflict, rewrite queued work and disappear while
networks, workers and deployments fail. The simulator checks for lost or duplicate work, misplaced blame and breakage
on main or production caused by trib. Its clock runs an hour in seconds.

```
go test ./internal/engine -run TestSimulation -v                # a few, as part of the tests
go test ./internal/engine -run TestSimulation -v -sim.for 10m   # as many as fit in 10 minutes
go test ./internal/engine -run TestSimulation -sim.seed 7       # one, and all that happened in it
go test ./internal/engine -run '^TestCombinedSimulation$' -v    # stacks that land together
```

Repeat a failure with the command it prints. With workers or production, simultaneous events can change order, so retry
if needed. `-sim.report /tmp/seeds.jsonl` records coverage and cost per seed.

## Checking protocols with TLA+

Run `script/formal` for fast bounds, `script/formal --stage soak` for larger bounds or `script/formal --stage nightly`
for progress checks. The runner installs [TLX](https://github.com/tlaplus-x/tlx) through mise.
Add `--checker tlc` to any command for the reference check. It installs Java through mise and verifies the TLC download.
Nightly runs both checkers. Fast checks require a reachable success. If `NoSuccessYet` holds, check the bounds.

Run `script/formal Landing --examples` to see a successful execution and the expected violation for each weakened guard.
Read from State 1. Each heading names the action producing that state. Compare saved and remote refs. In `partial`,
a watcher sees a missing branch, then a new marker, then deletes it without confirming the branch (acd706604).

Add a predicate to `formal/Landing.tla`, list it under `INVARIANTS` in `Landing.cfg` and pair a guard's fault name
with the expected invariant in `Landing.mutations`. Map actions to Go beside their definitions.

Soak's `formal-conformance` matches five two-client simulations against Landing, Takeover and Evidence, inferring
local steps. It also replays staging passes and a production rollback with one watcher and stable staging during
checks. Two-clone fixtures compare interrupted and retried releases with step logs. Quarantine simulations
restart the watcher immediately after the second repair or after restoring work.

Run `script/formal --trace`. Add `Continuity`, `Depot`, `Publication`, `Quarantine`, `Deployment`, `Resize` or `Rollout` for one protocol, `--seed 3` for one
two-client landing run or `--stage nightly` for 16 landing, four deployment and four quarantine seeds.
Find the failing `index` and `cursor` in the observations.

Run `script/formal --counterexamples` to replay the fast mutations of all models in Go. Add a model
name to focus on one, for example `script/formal --counterexamples Deployment`. Copy the printed `go test`
command to rerun a schedule without a model checker. Soak runs both directions in `formal-conformance`.

When changing a protocol or fixing a race, [choose a model and update its checks](formal.md).
That page lists the bounds and assumptions for each model.

## Trying the queue under load

`go run ./load` copies the repository, and lets made-up agents land work there with a real `trib watch`. It prints how long they waited,
and exits with status 1 if something broken reached main or got lost.

```
go run ./load -agents 30 -check 5s             # 1 in 10 fails, and 1 in 10 conflicts
go run ./load -break-after 5s -beside 4 -watch -quarantine  # someone breaks main
go run ./load -down-after 5s -down-for 30s     # the environment breaks, so the line has to stop
go run ./load -parts 4 -evidence -declare      # agents that run the checks first, and checks with files
go run ./load -trib path/to/another/trib       # compare with another version
```

### Comparing queue policies

`go run ./load/queue` replays the same arrivals with other orders and batch rules, in a model where checks always pass. The trib that you
run doesn't have these.

```
trib bottlenecks -json > /tmp/trib-timings.json
go run ./load/queue -timings /tmp/trib-timings.json -interval 4 -batch 32
```

`-interval` is the average number of seconds between requests. Compare the 95th percentile of the wait with the worker seconds for each
change.

With `-evidence` it compares what agents could check before handing over: their own base, the latest main, or what they expect at landing.
This uses the [sample workload](https://github.com/getstackit/trib/blob/main/load/queue/testdata/README.md):

```sh
data=load/queue/testdata
go run ./load/queue -evidence -trace "$data/changes.json" -timings "$data/timings.json" -keep-tip
```

`go run ./load/queue -help` has all flags. Try what looks good with `./load` before you believe it.

### Measuring verification cost

```sh
go test ./internal/engine -run '^$' -bench '^BenchmarkEvents$' -benchmem -count 5
go run ./load -agents 5 -each 4 -seed 1 -check 1s -latency 50ms
```

Compare on the same idle machine with the same Go version and flags, more than once.

### Extended verification

A GitHub workflow runs ten minutes of simulations and the benchmarks on main every night, and keeps the reports for 30 days. To compare a
candidate with production yourself:

```sh
script/verify run /tmp/candidate --revision confidence/staging
script/verify run /tmp/running --revision env/production
script/verify review /tmp/candidate --baseline /tmp/running
```

Add `--duration 1m --seed 2` for a shorter run. It runs code from those commits, so only use ones that you trust.

## Releasing trib

1. Write upgrade instructions in `RELEASES.md` under a heading such as `## 0.3.0`.
2. Check eligibility with `trib promote release`. The production commit must land a change and run a full check.
3. Open **Releases**, choose **Review** and enter the version. GitHub builds images, binaries and the Homebrew formula
   from that tag. Rerun failed builds on GitHub and promote the same version and commit again. **Never move the tag.**
4. [Update the Railway template](#publishing-the-railway-template). Both `release-downloads` and `release-template` must pass.

To try the packaging of a commit on main without publishing:

```sh
gh workflow run trib-run.yml --repo getstackit/trib --ref main \
  -f kind=check -f check=release-rehearsal -f commit="$(git rev-parse origin/main)" \
  -f command='script/check-release --snapshot' -f fresh=true
```

To see the list of changes that will be added to the release notes, or to add it again if that failed, with the id from
`trib releases -json release`:

```sh
script/trib promote -json release | go run ./adapters/internal/trib-hook-release-notes -preview
GH_TOKEN="$(gh auth token)" go run ./adapters/internal/trib-hook-release-notes -retry ID
```

The watcher's login has to be able to write contents and actions on GitHub. The secret `HOMEBREW_TAP_GITHUB_TOKEN` may only write contents of
`getstackit/homebrew-tap`.

### Publishing the Railway template

Follow the **Release** workflow summary’s editor link and publish both image tags together with the listed changes.
`release-template` retries every five minutes. To reproduce, run `deploy/railway/check` with Node.js 24 and npm
at the release tag with `deploy/railway/template.mjs` from main.

To test a draft, run `deploy/railway/create WORKSPACE --template` from a tagged checkout with Node.js 22.6 or newer,
npm and the [Railway CLI](https://docs.railway.com/cli) signed in. This creates a billable project and an unpublished draft.

Expose only Host port 8080. Set [replica limits](railway.md#deploy-a-release) on deployed services.
Deploy without entering variables, run [the first check](railway.md#check-a-github-repository), redeploy Host and
check another commit. Delete test projects after verifying the [published template](https://docs.railway.com/templates/publish-and-share).

## The Git protocol

trib keeps all its state in refs. After `trib status` you can look at your copies:

```sh
git for-each-ref --format='%(refname) %(objectname:short)' refs/trib
git show refs/trib/queue/main:report.json
git log --first-parent --format=%s refs/trib/passes/fast
```

A report is a commit with a single file, `report.json`. Only the tip counts, except for events and passes.

| Ref | Who writes it and what it points to |
| --- | --- |
| `refs/tags/confidence/<stage>` | The verifier marks the commit that passed the stage. |
| `refs/tags/env/<stage>` | The watcher records the commit it observed running. |
| `refs/trib/passes/<stage>` | The verifier records earlier passes as commit IDs in commit subjects. |
| `refs/trib/branches/<branch>` | Each clone mirrors a remote branch here on fetch. These copies stay local. |
| `refs/trib/announcements/<branch>` | The client records `Trib-Start` or `Trib-Drop` on an empty commit whose parent is the branch tip. Where only branches can be pushed it uses `refs/heads/trib/requests/@announce/<branch>`. |
| `refs/trib/requests/<target>/<branch>` | The client submits a marker commit whose only parent is the requested tip. |
| `refs/trib/queue/<target>` | The watcher reports the current attempt and recent decisions. |
| `refs/trib/workers/<target>` | The watcher advertises its capabilities and activity to clients. |
| `refs/trib/live/<stage>` | The verifier reports progress and recent results. |
| `refs/trib/events/<target>` | The watcher publishes batches of events and periodically compacts the history. |
| `refs/trib/hotfixes/<stage>` | The watcher reports hotfix activity for the stage. |
| `refs/trib/promote/asked/<stage>` | The client publishes the latest promotion request. |
| `refs/trib/promote/done/<stage>` | The watcher reports promotion attempts and their outcomes. |

How work lands:

1. The client pushes the branch and a request, in one push. The request is an empty commit on top of the exact commit to land. A slash in the
   target's name becomes `%2F`. Where only branches can be pushed, it goes under `refs/heads/trib/requests/` instead.
2. The watcher checks the merge with the target.
3. It pushes the merge, the removal of the request, the reports and the events in one atomic push. The target has to fast-forward, and leases
   protect a newer request and the event log.
4. If the answer to that push gets lost, it fetches. If the target has the merge, the work landed. The `Trib-Landed` trailer tells clients.
