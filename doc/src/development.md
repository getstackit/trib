# Developing TRIB

## Trying the queue under load

`go run ./load` shows how the merge queue copes when many agents hand over work at
once. It copies the repository to a temporary directory, runs `trib watch -land` on the
copy, and lets made-up agents land branches there. Some of them conflict or fail, and
are mended and handed over again. It prints `trib times`, how long the agents waited
and how often the check ran. It exits with status 1 if something broken reached main,
or something got lost.

```
go run ./load -agents 30 -check 5s             # 1 in 10 fails, and 1 in 10 conflicts
go run ./load -flaky 15 -broken 0 -conflict 0  # nothing should be handed back
go run ./load -break-after 10s -over 30s       # someone breaks main on the way
go run ./load -break-after 5s -beside 4 -watch -quarantine  # and pushes good commits with it
go run ./load -down-after 5s -down-for 30s     # the environment breaks, so the line has to stop
go run ./load -parts 4 -evidence               # four checks, and agents that run them first
go run ./load -parts 4 -evidence -declare      # the same, but each check declares its files
go run ./load -trib path/to/another/trib       # compare with another version
```

Nothing reaches the repository it copied, or that one's remote.

### Comparing queue policies

`go run ./load/queue` replays the same arrivals with different orders and rules for
starting one batch ahead. These are experiments. The flags only affect the model.

```
go run ./load/queue -interval 4 -batch 32 -limit 3
go run ./load/queue -interval 4 -batch 64 -floor 6
go run ./load/queue -interval 0 -changes 68 -batch 0
trib bottlenecks -json > /tmp/trib-timings.json
go run ./load/queue -timings /tmp/trib-timings.json -interval 4
```

The model defaults to a ceiling of 64 and a floor of six. With `-timings`
it uses successful median times for this repository's fast checks,
rounded to whole seconds with a minimum of one. It needs a sample for each.
It accepts both the combined static analysis job and the older separate
vet and lint checks.

The interval is the average number of seconds between requests. Zero sends them all
at once. A batch size of zero lets all waiting work land together. Each row uses
the same seeds. Compare the wait from arrival to landing, especially the 95th
percentile for large changes (500 lines), with the worker seconds spent per change.
Finish time is the average time until the last request lands.

- `fifo` takes requests in arrival order. `small` prefers fewer lines. The bounded
  orders prefer fewer lines, an older base, or the least additional check time in
  the batch so far. At most `-limit` younger requests can land before a waiting
  request. Work in the same batch lands together.
- `off` waits for the current batch to land. `eager` starts a successor as soon as
  one request is ready. `fixed` waits for `-floor` requests, and `full` for a full
  batch. `median` and `mean` use the last 20 completed batch sizes, rounded up and
  at least `-floor`. These thresholds never hold up the front of the queue.

All requests in this model are eligible and merge cleanly. Each batch runs the
union of the affected checks once, with fixed durations for four engine checks,
one page check and four shared checks. The successor can use spare slots. Size
and base age vary independently of the files changed. Git takes no time and
checks always pass. Use `./load` or the engine simulator to exercise the actual
watcher, including what it does when checks fail.

### Comparing evidence strategies

Use `-evidence` to give the same changes to five policies. To repeat the
comparison with the [sample workload](https://github.com/getstackit/trib/blob/main/load/queue/testdata/README.md), run

```sh
data=load/queue/testdata
go run ./load/queue -evidence -trace "$data/changes.json" -timings "$data/timings.json" -keep-tip
go run ./load/queue -evidence -trace "$data/changes.json" -timings "$data/timings.json" -keep-tip -stop-at 4
go run ./load/queue -evidence -timings "$data/timings.json" -keep-tip -changes 100 -seeds 100 -coverage 70 -shared 95 -interval 5
```

- `branch` checks each change on its original base.
- `latest` checks it on what had landed when the agent started checking.
- `predict` also includes earlier work already handed over, even if still being
  checked. The agent can't see work handed over in the same second or later.
- `narrow` gives each of the four engine checks its own inputs. A change to
  one part runs one check. Shared changes still need all four.
- `narrow+predict` combines narrower inputs with queue prediction.

Every edit adds unique content. Evidence matches only if the agent checked
exactly the edits affecting that check in the final batch. Requests land in
handover order with the given `-batch` and `-slots`, one batch at a time.
Agents run affected checks in parallel before handover. `-timings` uses the
commit median for agents and the usual duration for landing, falling back to
the latter for missing commit times. Without timings both use the built-in
durations. `-keep-tip` pays for a second pass in parallel where an agent checks
different inputs from the original tip. `-stop-at 4` sticks to the tip for a
check with four or more known pending edits affecting it.

For generated work, `-interval` controls when changes are ready for checking.
`-coverage` is the percentage with agent checks (default 100), and `-shared`
is the percentage of engine changes touching all four parts (default 50).
A fixed `-trace` supplies these choices instead.

**Reuse** is the share of affected landing check time saved by evidence.
The dashboard also counts checks whose files never changed. **Clear** counts
batches needing no checks. **Miss/tries** counts unused predictions out of
checks on different inputs from the branch. **Waste** is their share of
agent seconds per change, already included in the total. **Wait p95** starts
at handover and **end p95** starts when the edit was ready to check.
The model assumes enough agent capacity, no merge conflicts, no failures,
no withdrawals and no cost to prepare a merge. Compare policies on the same
workload before testing a change with real workers.

## Simulating many clients

`go run ./load` measures how fast the queue is. The simulator asks something else: does
everything end up right, whatever happens on the way? Each simulation has a handful of
made-up clients that share a repository for half an hour or so, with a real `trib watch`
and `trib land`. What happens is random: they make conflicting changes, break things,
stack branches, change work that is queued, push straight to main, or never come back. The
network fails, checks are flaky or can't tell, the environment breaks, and the watcher gets killed in the
middle of a push. In half of the simulations, workers run the checks, and
those stop, crash, get slow, or can't be reached for a while. Some runs let the watcher
start more workers when checks wait and stop them again after five idle minutes. The
minimum can be zero, so the next check has to wake the workers up again. A request to
change the number of workers can fail, be refused, or lose its reply after it succeeds.
Workers can take several minutes to start or run out of disk space during a check.
Half of the simulations have a production, some with a staging in front of it. Somebody
promotes what trib offers and now and then goes back, while others put hotfixes on top of
what runs there. Some of those skip checks, are broken, or conflict with main, and then
main needs them in another form. In half of those, hotfixes have rules of their own, and
somebody has to answer for each. Deployments take a while and can fail.

```
go test ./internal/engine -run '^TestCombinedSimulation$' -v    # six stack landing schedules
go test ./internal/engine -run '^TestCombinedSimulation$' -sim.seed 3 # replay a conflicting push
go test ./internal/engine -run TestSimulation -v                # a few, as part of the tests
go test ./internal/engine -run TestSimulation -v -sim.for 10m   # as many as fit in 10 minutes
go test ./internal/engine -run TestSimulation -v -sim.budget 1m # the same, but stop in the middle of one
go test ./internal/engine -run TestSimulation -sim.seed 7       # one, and all that happened in it
```

Add `-sim.report /tmp/seeds.jsonl` to record each seed's coverage, failures,
real elapsed time (`elapsed_ns`) and Git costs by command (`git`). The process counts and
CPU nanoseconds cover the same Git commands as `-git.callers`. Setup and independent
checks that invoke Git directly are outside those counts. Compare seeds with the
same work and parallelism.

It has to settle within a few hours, on its own clock, and then:

- main has every line of all work, once, and nothing that was taken out
- main was never rewritten, and trib never pushed something broken to a good main
- the tags were only ever on commits that are good
- nothing is queued, held or in quarantine any more, and nothing landed twice
- production runs the end of main, only ever got what passed its checks or is a hotfix that
  says what it skips, and never lost a hotfix to something newer from main without it
- no work was handed back, reverted or left in quarantine without something wrong with it,
  unless checks were flaky, or main was broken before any commit had passed

The code base is made up too: lines that define a symbol, use one or are a bug. So the
simulator can tell by itself what is good, and doesn't have to believe trib.

It takes about a second per simulated minute or less, because the clock jumps to the next
thing that happens. Checks take no real time, only git does. The same seed gives the same
simulation, so a failure prints the command that repeats it. With workers or a production,
several things happen in the same moment and their order can differ, so it may take a few
tries. The log of the one that failed is kept.

## Releasing trib

1. Keep upgrade instructions in `RELEASES.md` under a heading such as `## 0.3.0`.
   The watcher needs GitHub Contents write access to tag the commit and Actions read access
   to follow the release. Give it Actions write access to dispatch the download check.
   Give this repository's
   Actions secret `HOMEBREW_TAP_GITHUB_TOKEN` Contents write access to `getstackit/homebrew-tap` alone.
2. Production checks that the page is up and the watcher has recently reported the same
   version with landing enabled. For a release the `proven-landing` promotion hook also waits
   for that exact commit of TRIB to land work it had to check. It reads `trib=` and `checked=`
   in the `Trib-Landed` trailers on main. A landing that reused every check or recovered all
   its results from a previous watcher does not count. A quiet queue can leave a release
   pending without holding up production. Use `trib promote release` to see the hook's answer.
   Once it passes, open **Environments**, choose **Review release** for **release**,
   enter the stable version, check the commit and confirm. For the first release use a production
   commit that includes this workflow, the updated watcher and the dashboard.
3. The tag starts the Release workflow. It publishes both images, then GoReleaser publishes the
   binaries, checksums and upgrade instructions on GitHub. After testing the formula on Linux
   and macOS, the workflow updates the tap. Follow its progress from the promotion review.
4. TRIB sends `release-downloads` to [GitHub Actions](monitoring.md#running-checks-on-github-actions).
   It checks that the latest stable tag points to the promoted commit, downloads all four
   archives, verifies their hashes and contents, and compares the generated formula with
   the public tap. An unavailable runner leaves the check unresolved.
5. If a distribution job fails, rerun the failed jobs on GitHub. Once they pass, repeat the
   promotion with the same version and commit if TRIB reported a failure. Never move the tag.

To rehearse packaging on GitHub without tagging, publishing or using the tap token,
run the same read-only workflow on a commit that is already on main.

```sh
gh workflow run trib-run.yml --repo getstackit/trib --ref main \
  -f kind=check -f check=release-rehearsal -f commit="$(git rev-parse origin/main)" \
  -f command='script/check-release --snapshot' -f fresh=true
```

With GoReleaser 2.18.0 and an empty `dist`, `script/check-release --snapshot` runs
the rehearsal locally. It builds all four archives and tests formula generation.
The checks have no publishing credentials. Keep tag creation and tap updates out
of these commands because TRIB can retry them.

Preview the changes that the `promoted` hook will append to the GitHub release.

```sh
script/trib promote -json release | go run ./adapters/internal/trib-hook-release-notes -preview
```

The preview makes no changes. It groups up to 20 recent changes by commit prefix
(`feat:`, `fix:`, or `!` before the colon for a breaking change) or branch prefix
(`feat/`, `fix/`, `breaking/`). Other work appears under **Other changes**.
Keep upgrade instructions in `RELEASES.md`. The hook preserves them and links
to the full comparison. If it fails, take the promotion id from `trib releases -json release`.
With `trib` on PATH, a current clone of `getstackit/trib` and a GitHub login that can edit
the release, retry only the notes with
`GH_TOKEN="$(gh auth token)" go run ./adapters/internal/trib-hook-release-notes -retry ID`.
An existing summary is left alone.

## Developing trib

Install [mise](https://mise.jdx.dev), review and trust this checkout with
`mise trust`, then run `mise install` for the pinned Go and golangci-lint.
Run `mise tasks` to list the tasks. Use `mise run check` to check your working
tree before staging. Keep using `script/trib commit` to verify the staged files
and record evidence. In a cloud container that can't download mise, `script/cloud-setup` gets all of
that from npm and Go's module proxy.

| Command | What it does |
| --- | --- |
| `mise run build` | Build the CLI and adapters in `.bin/` |
| `mise run compile` | Compile all packages without writing binaries |
| `mise run fmt` / `mise run fmt:check` | Format Go files or list those that need formatting |
| `mise run vet` / `mise run lint` | Vet or lint the full tree |
| `mise run lint:changed` | Lint changes since the branch split from `origin/main` |
| `mise run test` | Run all Go tests |
| `mise run test:engine:2` | Run just the second engine shard (1 through 4) |
| `script/profile-engine` | Time all four engine shards together and show the longest and last tests (Python 3.11+) |
| `mise run test:packages` | Run Go tests outside the engine package |
| `mise run test:scripts` | Run the Python tests for repository scripts |
| `mise run soak` | Run two simulations at a time for 75 seconds starting with the current hour's seed, or that of `TRIB_BEGAN` |

Run `script/lint` to check Go changes since the branch split from
`origin/main`. Pass a different base to check just one part of a stack,
or `--all` to check the full tree without Git history. The script uses
mise when available and falls back to building the same linter with Go.
The fast stage runs `script/lint --all` on every candidate tree.

Compiling the engine with its tests takes more memory than anything else here.
Checks that need it start through `script/with-engine`, which compiles it once
for all of them. Use it for a new check that compiles the engine too, and keep
its flags the same in each, or a worker compiles the engine again.

For the documentation site, see [Building the docs](https://github.com/getstackit/trib/blob/main/doc/README.md).

TRIB's worker image links its bundled tools into mise for the `checks` user.
When updating Go, change `mise.toml`, `go.mod` and both Dockerfiles under
`deploy/` together. Keep golangci-lint in sync in `mise.toml`, `script/lint`
and `deploy/Dockerfile` so workers can start without downloading tools.

Build the current checkout with `go build ./apps/trib`. The module root also
runs the same CLI so existing install commands keep working. Command parsing
lives in `internal/cli`. Both the CLI and the web server in `internal/server`
use `internal/engine` for verification, landing, and repository status.
`internal/ui` embeds the dashboard from `web/` and the project list from `host/`.
The sign-in and connection forms live in `internal/ui/templates`.
The JavaScript tests live in `internal/ui/test` and the browser checks in `internal/ui/design`.

For the agent workflow, including Stackit worktrees and the Git fallback,
see [AGENTS.md](https://github.com/getstackit/trib/blob/main/AGENTS.md).

Use `script/trib` in place of `trib`. It builds the version at
`confidence/fast`, the last one to pass, so a broken change can't approve itself.

The launcher needs Python 3. It shares the CLI and adapters across worktrees in
`$XDG_CACHE_HOME/trib/bin/<commit>` (by default `~/.cache/trib/bin/<commit>`).
Each run removes versions unused for seven days. Older checkouts may still
use their own ignored `.bin` directory. Go manages its module and build caches
separately.

To limit Go build cache growth on a development machine, run
`git config --local trib.goCacheGiB 15` in this clone. Its worktrees share
the setting. Before `script/trib commit` or `script/trib run`, at most once
an hour, the launcher removes the oldest regular build artifacts until they
fit the target or only files used within three hours remain. This affects
other projects sharing that Go build cache. It leaves downloaded modules,
cached executable directories and fuzz inputs alone. To disable trimming,
run `git config --local --unset trib.goCacheGiB`.

Work on trib goes through its own queue. Commit with `script/trib commit`, then run
`script/trib land` on your branch. Run `git fetch origin tag confidence/fast --force`
first if your clone doesn't have the newest version.

### Reading Git's objects directly

Starting Git takes a few milliseconds, and TRIB asks it a lot. So for short histories
and recent commits TRIB reads Git's own files instead, and asks Git about everything
else. That mostly helps the engine tests, which start many thousands of programs.

Set `TRIB_DIRECT_READS=off` to have Git read every commit, tree and file. Results are
the same, only slower, so use it to see if a problem comes from those reads:

```sh
TRIB_DIRECT_READS=off trib status
```

A new shortcut has to read through `objects` in `internal/engine/objects.go`, or that
setting misses it. Add one only if it makes the tests measurably faster.

### The Git protocol

Run `trib status` to refresh a clone, then inspect the local copies with Git.
For a repository with a queue on `main` and a stage called `fast`, try

```sh
git for-each-ref --format='%(refname) %(objectname:short)' refs/trib
git show refs/trib/queue/main:report.json
git log -1 --format=%B refs/remotes/origin/main
git log --first-parent --format=%s refs/trib/passes/fast
```

A ref may be absent until its first update. A report is a commit with a
single file, `report.json`. Read the tip for the latest state. Only the
event log and pass history below need a walk through earlier commits.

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

#### Following a landing

1. The client pushes the work and a request. A slash in the target name
   becomes `%2F`. A client restricted to branches can put the marker under
   `refs/heads/trib/requests/` with the same suffix.
2. The watcher checks the proposed merge with the target. The marker ID
   identifies the attempt. Its parent supplies the work to merge. A later
   push to the work branch can invalidate the request.
3. The watcher rechecks the requests and pushes the target update, marker
   removals and associated reports and events atomically. The target must
   fast-forward. A lease on each marker prevents deleting a replacement
   request. A lease on the event log protects concurrent appends.
4. If the push loses its reply, the watcher fetches again. If the target
   already contains the merge, the landing succeeded. The merge carries
   a `Trib-Landed` trailer so clients can find it after the marker is gone.

#### Following verification

A `Trib-Evidence` trailer records a passing check. Its key depends on the
check inputs and command, so a reworded commit can reuse the result.
The confidence tag gives the current answer. When moving an existing tag,
the verifier records the displaced commit in the pass history in the same
atomic update. It checks the expected old values of both refs. A watcher
can read a repository that has a confidence tag and no pass history.

### Measuring verification cost

Run these from the repository root. The first measures JSON encoding, decoding
and replay, and log compaction in memory. The second runs real agents and a
watcher in a temporary copy with simulated checks and network delay.

```sh
go test ./internal/engine -run '^$' -bench '^BenchmarkEvents$' -benchmem -count 5
go run ./load -agents 5 -each 4 -seed 1 -check 1s -latency 50ms
```

Compare revisions on the same idle machine with the same Go version, seed and
flags. Record the commit and keep the raw output for each run. Compare repeated
runs before interpreting a change. The load command includes time spent mending
work in its wait percentiles. With fewer than 100 landings p99 is the longest
wait. Simulation minutes use a virtual clock and do not measure throughput.

### Extended verification

The nightly GitHub workflow runs a ten-minute simulation on main and takes
five samples per event benchmark. It retains logs and reports for 30 days.
It has read-only access and does not move confidence tags or deploy anything.
A failed run leaves logs instead of a passing report.

The report includes Git process counts and CPU time by command from the
engine test profiler. Coverage varies by night, so the workflow also runs
seed `202612251002` on main and its first parent (`--git-baseline HEAD^1`).
It compares these runs only when event counts by kind and check counts
match. It flags increases of at least 5% in processes or 10% in CPU for
investigation. These are advisory. See `fixed.log` and `baseline.log` for
costs by caller. Use `soak.log` for the full run.

To run it locally, use Python 3.9 or newer, Go, Git and tar. Run from the
repository root and give each run a new directory. The script runs code from
a temporary archive of the named revision (default HEAD), so use trusted
commits only. Local edits are excluded.

```sh
script/verify run /tmp/candidate --revision confidence/staging
script/verify run /tmp/running --revision env/production
script/verify review /tmp/candidate --baseline /tmp/running
```

Review reads the current production preview with `script/trib promote -json
production`. It checks both revisions before comparing fixed-seed Git costs and
median time per operation. Positive percentages mean higher costs. Use the same
machine and Go version under similar load. Repeat the measurement to
confirm a difference.
Omit `--baseline` to review only the candidate, for example when production
predates the benchmarks. Use `--stage` to review another environment.

Use `--duration 1m --seed 2` for a shorter run. The budget stops new seeds
from starting. Look in `soak.log` for coverage, `bench.log` for raw samples
and `report.json` for the exact revision and completed seeds. Reproduce a
failure on that revision with `go test ./internal/engine -run '^TestSimulation$'
-sim.seed 2`, replacing 2 with the failing seed.
