# Maintaining formal verification

When you change a protocol, check which promises depend on the change. Look at what another watcher can
read between writes, what survives a crash and what happens if Git accepts a push but loses the reply.
If the change introduces a decision or an interleaving the model misses, extend the model and the Go replay
in the same change. Use the [development commands](development.md#checking-protocols-with-tla) to run both.
For a refactor that preserves those decisions, run the existing checks.

## Changing a guarantee

1. Find the model below. If none covers the risk, start with the smallest model that can reproduce the race.
   Name the Go operations beside the actions in `formal/`. Split reads and writes wherever another actor can intervene.
2. State what must always hold as an invariant. For progress, say which actors must keep running and which services
   must recover. Include an execution that reaches the outcome you want.
3. Remove one protection with a named fault. Check that both TLX and TLC find the expected violation.
   If a check fails unexpectedly, compare the trace with Go before changing either the model or the guarantee.
4. Extend a deterministic Go simulation or focused test to observe the same decision. Compare independent observations
   such as a request and its published result. In `formal/trace/`, reuse the model's actions and make sure a corrupted
   observation fails. Document which steps the replay infers.
5. Measure reachable states and runtime. Keep small bounds in fast, expand them in soak and check progress nightly.
   Include new trace dependencies in `formal-conformance` in `trib.yaml`.

## Fixing a race

Keep the failing schedule as a Go regression test. When a model covers the race, keep a mutation that brings
the bug back. For example, after a second quarantine, losing the queue report used to lose undecided work
from the first. Compare `TestRestartImmediatelyAfterSecondQuarantine` with the `late` fault in `Quarantine.tla`
and the [fix](https://github.com/getstackit/trib/commit/5762f069a).

### Replaying a counterexample in Go

Run `script/formal Quarantine --examples` and look for the Go command after the violation. For example, `lease`
inserts a push between preparing a restoration and publishing it. Check that the competing commit remains on main.
The fixture gets the order of operations from the model checker and the expected commits from its own Git history.

Run `script/formal --trace Continuity` to restart between queue repair, landing and deployment writes.
Compare the main tree and request marker with the restored suspect and promotion report. Each restart
uses a fresh clone. `ArmCrash` suppresses the external effect and discards the local result after the
running claim. `Launch` waits for the effect. The replay infers the claim from the running report.
The same command runs `TestProcessRecovery` separately. Kill the watcher subprocess after the
remote accepts a push, after a queue claim and while the deployment command waits to return.
A fresh clone must restore the report and request review without repeating the command.

The same command checks induction in `ContinuityProof`. With `Limit = 0`, crashes stay enabled whenever
the watcher is up and the model forgets their count. Check both `Init` and every state satisfying
`Inductive` against all successors. Keep the type bounds inside the invariant so overflow is visible.
When adding an action, include it in the progress argument. After the last crash, work must remain
enabled until settled and decrease `Rank` at each step. Compaction cannot increase it.

For the partial fetch in acd706604, run `script/formal --counterexamples Landing`. The watcher reads branches before
submission and markers afterwards. Other schedules replace a marker just before Git receives the old deletion,
advance main or try to land a failing tree. Check the surviving request ID as well as the tip of main.

For the `order` fault in Landing, the second request for A must wait until B is on main. In
`resubmit`, let the first request land with B before publishing the second marker for the same commit.
Check that cleaning up that marker leaves main alone.

For Rollout, compare the step log with the attempt in the published report. The replay combines collecting
the first result and starting the second step because they share a call to `rollOut`. It injects a lost
worker result after a real effect and advances the confirmation deadline to test an environment still
running the old commit. A fresh fetch shows which report survived a competing update.

For Resize, run `script/formal --counterexamples Resize` to replay Railway histories against the deploy adapter.
Check both its answer and the request to start the worker. A resize in progress and a queued deployment
both say `deploying`. The replay supplies the previous revision and infers replica changes from Railway's scale marker.
In `skip`, an unrelated skipped attempt must leave the resize in progress. In `undated`, a missing
creation time must not let the promotion overwrite another rollout.

For Takeover, check that the old watcher can still merge and delete the marker without writing a report
in `retain`. For repairs, compare the repair commit with the queue restored by the new watcher. In `lease`, the new
watcher reads the log just before the repair push. Check that its first claim fails and the retry keeps the repair.

Run `script/formal --counterexamples Publication` to replay failed event flushes. In `mirror`, Git accepts
the push but updating local refs fails. In `ancestry`, a lost reply is followed by a failed ancestry check.
Compare the events fetched by a second clone after each step. In `compact`, a competing writer
cuts the log after a lost reply. Check the receipt from a fresh reader and the event count after retry.
A rejected push must still deliver the event on retry. The replay infers lease recovery within a flush from the final order of events.

Run `TRIB_FORMAL_FUZZ=1 go test ./script/internal/formal -run=^$ -fuzz=FuzzPublication -parallel=1 -fuzztime=1m`
to compare randomized Git schedules with PublicationTrace. Go minimizes a failing input and saves it
under `testdata/fuzz`. Keep the environment variable set when replaying the printed command.

For Evidence, compare the selected pass with the check that actually ran. The fixture supplies a trusted trailer
or a cancellable preview. For `stale`, it records a disproof between planning and use. Use Disproof to check
whether that decision reaches other watchers.

Run `script/formal --counterexamples Disproof` to test a full event buffer. In `overflow`, check the
published invalidations after a burst of unrelated events. In `live`, restart after a fresh pass and
check that stale progress cannot bring back the failure. In `stale` and `echo`, let the original watcher
publish a recovery after the replacement goes quiet. Have the replacement publish another failure or
send a heartbeat. Check that both the replacement and a restarted watcher still recognize the recovery.

For Depot, run `script/formal --counterexamples Depot` to replay partial uploads, competing publishers,
lost files and expired waits. Run `script/formal --trace Depot` to compare HTTP replies with the file
visible after each action. The fixture pauses uploads after one byte, advances a virtual clock and
simulates restart by interrupting uploads and leaving a partial file. It infers the wait from the retry
header. In `stale`, pause after the first open misses and check that the second open returns the intervening
upload. In `clock`, delay a renewal past expiry and check that Depot refuses it.
The reader looks up one required snapshot part. Eviction between reading the index and opening the
part must leave the checkout untouched. Corrupted traces install a missing part or replace the winning upload.

For Deployment, compare the confidence tag and archived passes from a second clone. In `deploying`, the environment
tag must advance while checks wait for the deployment to finish. A change before confirmation
must stop publication. A rollback after the confirmation sample can leave the tag ahead of the running version.
Run the deployment trace to check delayed replies across a newer promotion, rollback or hotfix.
A rejected completion must leave both the report and environment tag untouched.

For Hotfix, check where the fix is once both tasks are done: in line, on its branch or on main. A schedule stops the
hotfixer and the promoter only where they push. In `late`, the tag has to move before the promotion ends.

When extending replay in `script/internal/formal`, keep operations separate where Go allows an interruption. Reject a
schedule if it needs to pause inside a call that the fixture cannot split. Include the model's configuration,
fast bounds and mutations in the inputs to `formal-conformance`.

## Choosing a model

Each checker explores the reachable states within the bounds below. A replay checks only the observed schedules.
Neither establishes correctness of the whole Go implementation.

The bounds below follow fast, soak, nightly order. Progress assumes fair scheduling and eventual availability.

- **Continuity** starts with broken main, one pending request and one accepted single-step promotion.
  It allows 1/2/4 crashes and competing compaction. Progress needs a surviving watcher, successful
  Git operations and eventual host confirmation or a stop for manual review.
- **Landing** has two tips, one unrelated main advance, 1/2/2 watchers and 2/1/2 fresh markers for A. Rewrites
  withdraw work. Progress requires uninterrupted retries and fair selection among passing final trees.
- **Takeover** has two watchers, one request, one possible repair, 0/1/1 replacements and 1/1/2 interruptions.
  Compaction must preserve each owner’s last activity. Only an active newer owner excludes older writers.
  Progress needs a survivor and timeouts after silence.
  Full trace checks project one prepared push across arbitrary competing claims. Measure future-dated
  silence from first local observation, which resets on process restart.
- **Publication** retries one event alongside a new one, with up to 1/2/4 each of competing appends,
  compactions and failed ancestry checks. It assumes a surviving recorder with a unique ID, compaction
  by writers that preserve report edits, visible events within retention and atomic pushes with leases.
  Run the trace to check induction for a pending proposal across arbitrary cuts. New compactors
  discard receipts at least 5,000 event numbers old. If a missing receipt could have expired,
  inspect the remote history before restarting the recorder. A restart loses unsent events.
  Older recorders need their original receipts, which have no collection frontier.
  Progress requires continued retries and eventual access to Git history.
- **Evidence** varies 1/2/3 inputs across two platforms and one restart. It trusts producers, declared inputs,
  legacy platformless passes and distinct keys. Reuse needs stable compatible inputs and unmuted recovery.
- **Disproof** races two publishers and a restarting reader over 2/2/3 keys, repeating failures from soak.
  The model reduces each buffer to two slots. The replay fills the real buffer with 2,000 events after a
  failure or 1,999 after a pass. Validity depends on the latest observed log.
  Progress requires timeouts and continued retries by both writers and the restarting reader.
- **Depot** has one snapshot reader and two workers sharing one HTTP key, at most 1/2/3 service restarts and 1/2/2 evictions.
  It assumes atomic links, a persistent volume, space for the retry hint and no outside writes. It splits
  the first miss from the decision to build and collapses repeated busy probes into one wait. A delayed
  renewal can cross expiry while the publication lock is held. Progress needs time to advance
  and each worker to finish or abandon its build. Duplicate builds are allowed.
- **Deployment** has 3/3/4 commits and 1/2/2 verifiers. A later repair cannot qualify a skipped commit for
  rollback. Progress needs deployments to end and staging to stay on the latest passing commit.
  Environment observations can age before publication.
- **Resize** checks the worker deployment decision after the page updates, with up to 2/3/6 resizes and one
  competing rollout, which can lack a creation time. History is complete and ordered and can include
  one unrelated attempt that never ran. Progress needs resizes to finish
  and polling to continue. Changes after the adapter reads the history fall outside this decision.
- **Rollout** has two watchers, two steps, 2/2/3 promotions and 1/1/2 interruptions. A non-shared step starts at most
  once per promotion. Progress needs a result or timeout. Unknown outcomes require manual promotion.
- **Hotfix** has one hotfix, 3/4/4 commits after the first on main, 2/3/3 promotions and 1/1/2 interruptions. It assumes that
  only trib deploys and that a promotion which ended has no later effect. Going back on purpose may drop the hotfix. Progress needs
  deployments to finish and main to accept the merge.
- **Quarantine** allows 2/3/4 breaks and one fewer restart. Recovery assumes waiting work, independent changes,
  repeatable failures and conflict-free replay. Check induction for one good suspect across arbitrary\n  later repairs and crashes. `script/formal --trace Quarantine` compares commit trailers, the queue
  published with each repair and the actual files. It infers local checks between pushes. Reproduce the historical crash
  with `script/formal Quarantine --examples`.
