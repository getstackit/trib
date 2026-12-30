# Checks and evidence

## What stays between runs

A check's checkout stays on the machine for its next run. trib changes only the
files that differ, and leaves those that git ignores: `node_modules`, `target`,
compiled output. So build tools carry on from what they already know, at the same
path. On a Go project with 80 packages, a change to one of them takes 0.4s to check
instead of 9.4s. A check that throws its state away itself, such as one that starts
with `npm ci`, gains nothing.

Old files can mislead a check, so trib doesn't let them decide:

- If a check fails with files from an earlier run, it runs again from nothing, and
  that answer counts. If it passes, those files are deleted. `trib commit` shows you the
  first failure meanwhile, and [does the same for every failure](setup.md#failures-that-arent-yours).
- Files from a run that was interrupted, or of a different command, aren't used.
- `trib watch` checks the newest verified commit again from nothing once an hour, if
  there is a new one, even if it came with evidence. If a check fails there, `trib
  status` and the page say so. Until it passes on a newer commit it always runs from
  nothing, and evidence for it is ignored. Machines that have fetched that answer
  delete what they kept for the check. Change how often with `-clean-every`. It
  stops when there are checks to run that somebody waits for, and starts again after
  them, unless it was put off for that long already.
- The search for what broke, and the check of a revert, always start from nothing.

`trib times` shows those hourly runs as `clean`, so you can see what keeping files
saves. Add `-clean` to `trib commit`, `trib run` or `trib watch` to start from
nothing. The files are in `trib` in your user cache directory, usually `~/.cache`,
and are safe to delete while no check is running.

## Checking only what a change affects

By default, a change to any tracked file outside `ignore` changes the evidence key for
every file-based check. Use `files` to tell TRIB which inputs a check needs.

```yaml
checks:
  web:
    run: cd web && npm test
    files: [web, shared, package.json]
  api:
    run: make -C api test
    files: ["api/**", shared, "!api/docs"]
  links: ./check-links
```

Suppose two branches change `web` and `api` separately. If each has trusted evidence
for its own check and neither changed `shared`, TRIB can reuse both passes on the
merge. The `links` check sees the whole tree, so it needs a pass on the combined files.

Patterns are paths from the top of the repository. A directory stands for all that is in
it, `*` stays within one directory, and `**` goes through any number of them. `!` leaves
files out, and wins. With only those, the check gets everything else: `["!docs"]` is a
safe start, because it includes new files by itself. YAML needs quotes around a pattern
that starts with `!` or `*`.

### Files that never need a build

To let changes to documents through without running anything, list them once at the top of
`trib.yaml`:

```yaml
ignore: ["*.md", docs]
```

- No check gets those files, so a change to only them runs nothing. A check that does need
  some, such as one for links in documents, declares its own `files`, and those win.
- They need no deployment either. If an environment runs one commit, and all that landed
  since only changes ignored files, the newer commit counts as passed there as well. So
  nobody has to promote it. `env/staging` stays at the commit that really runs.
- The patterns are the same as for `files`, but without `!`. Leave out whatever ends up in
  what you build or deploy.

What deploys on every commit goes on doing that until you tell it not to. On Railway,
give the service watch paths for everything else, such as `/src/**` and `/package.json`.
Don't use ones with `!`: when we tried, Railway also skipped commits that changed code
together with a document.

The risk is a check that needs a file it doesn't declare, since a change to that file
could then break it unnoticed. trib limits that in four ways, which go for ignored files too:

- The check gets a checkout with only those files, and no history. If it needs another
  one, it normally fails the first time, on the machine of whoever declared it. The
  `.gitignore` and `.gitattributes` files that apply come along.
- If a pattern matches nothing, or nothing is left, the check gets all files, and trib
  says so.
- Some checks don't mind that a file is missing, such as one that looks for all files of
  a kind. The hourly check from nothing (see above) therefore gives every check all
  files. If one fails there, trib looks for the commit that broke it since the last time
  that went well, and names it in `trib status` and on the page.
- If such a check fails with all files but passes with those that it declares, trib stops
  using that declaration. The check gets all files, on every machine, until its `files`
  or what it ignores change.

So a miss of that kind can stay on main until the next hourly check, which only `trib
watch` does. Nothing is reverted or quarantined for it, because the last verified commit
may be broken as well. A check that depends on something outside the repository isn't
helped by any of this, with or without `files`.

The search for what broke skips commits that changed nothing the check gets to see. A
stage with an `environment` ignores `files`.

## Checks that hang

A check that never ends would keep everything behind it from landing. So `trib watch` stops
one in the first stage that takes three times as long as it usually does, but not before it
had 5 minutes. The usual time is the middle one of the times it passed, so there is no
automatic limit until it has passed three times.

If several requests are being checked together and only automatic timeouts
prevented the batch from passing, the watcher lets the other checks finish.
It retries just the timed-out checks once in fresh checkouts of the same
merge before splitting the batch. A second timeout, a failed test or a
limit in trib.yaml follows the ordinary failure path. A single request
still gets its normal confirmation run for twice the usual time, with
the same 5 minute minimum.

You can set the limit, which then also counts in later stages and when you run checks yourself:

```yaml
checks:
  test:
    run: go test ./...
    limit: 20m
```

What stops the check is the signal `QUIT` at first. Go and Java programs answer that with what
each of their threads was doing, so the output usually shows where it hung. After 5 seconds
the rest is killed.

A check with [`runs_on`](monitoring.md#running-checks-on-github-actions) gets at least 30 minutes for a cold start unless you set a limit.

## Checks that couldn't tell

A check can fail for a reason that has nothing to do with the work: the database that it needs
is down, or the disk is full. If a check notices that, have it exit with status 75. That means
"I couldn't tell", and trib never counts it as a failure:

```yaml
checks:
  integration: |
    pg_isready -q -t 10 || { echo "the test database is down"; exit 75; }
    go test ./integration/...
```

- `trib commit` asks again twice, after 2 and 10 seconds. If there is still no answer, it commits
  nothing, says why, and exits with status 2, not 1.
- In the queue, another worker gets to try if there is one. After three tries the work is set aside
  and other work goes first. trib tries it again by itself, after longer and longer pauses of up to
  5 minutes, and as soon as that check passes for something else.
- trib hands the work back only if the check couldn't tell three more times, and passed for other
  work before each of those. Then something about the work keeps it from being checked, and the
  reason says so.
- If a check fails for the work and couldn't tell on main, nobody is blamed either.
- If another check fails, the work is handed back for that one.

The last lines that the check prints are the reason that people see, so say what is missing. Make
sure that the status gets through: `mise run` passes it on, but `make` always exits with 2. Older
versions of trib take 75 for a failure like any other, on the watcher and on workers.

## Work that trib gets no answer about

Sometimes a check can't even run, without saying so itself: a machine can't write one of the files, or trib itself runs into
an error. If trib has tried a piece of work by itself three times on the same commit and still can't
say whether it can land, it sets that work aside, and everything else goes first. Once the branch has
moved on, it gets one more try, and is handed back if there is no answer then either. The page has it
under "Set aside", with what went wrong.

If nothing else is in line, trib goes on trying, less and less often, as the machine may be why.

## What a check gets from your shell

Checks run with the environment of whoever starts them, so one can pass for you and fail
elsewhere. A check can say which variables it needs:

```yaml
checks:
  store:
    run: go test ./internal/store
    env: [TEST_DATABASE_URL]
```

Then it gets no others, except the usual ones, such as `PATH`, `HOME`, `TMPDIR`, the language,
those for proxies and certificates, and those that say where Rust, .NET, Java and pyenv are. `env: []` means only those. A missing one normally
shows the first time, on the machine of whoever declared it. trib.yaml has names and no
values. Evidence covers the names in `env`. It cannot tell whether their values or the tools
installed on a worker have changed.

A check can ask for credentials separately. Update the watcher and workers
before using `checks.secrets`. Older workers cannot take checks that need them.

```yaml
checks:
  fetch:
    run: ops/test-download
    env: []
    secrets: [READ_TOKEN]
```

The operator must grant the check access in [TRIB_SECRETS_FILE](release-script.md#limit-access-on-a-machine).
For example, on a standalone worker with `TRIB_SECRET_DOWNLOAD` set, use

<!-- not tested: operator policy, outside trib.yaml -->
```yaml
- {name: READ_TOKEN, env: DOWNLOAD, checks: [fetch], stage: soak}
```

Only `fetch` in `soak` gets the value as `READ_TOKEN`. A provider can supply it
instead. Step grants never apply to checks. Anyone who can change code a check
runs can use its credentials, including before landing for a first-stage check.
Use read-only credentials and run only trusted code on that machine.

TRIB starts each such check in a fresh checkout and masks the values it passes
in the output. It cannot recognize encoded or transformed values. The names
count toward evidence. Rotating a token alone does not rerun the check.
These checks cannot use `tests`, since external systems and test
reports could disclose a value.

When a tool version or a non-secret setting affects the result, make it a
[parameter](setup.md#checks-with-parameters) that the command uses.

```yaml
checks:
  calendar:
    run: go test ./calendar
    files: [calendar, go.mod, go.sum]
    env: []
    with: {GOTOOLCHAIN: go1.27.5, TZ: UTC}
```

Changing either parameter reruns the check even when the files in `calendar` stay the same.
Keep credentials out of `with` because parameter values appear in the command. For tools
installed by mise, pin the versions and use `mise` on the check so its settings and lock
files count too.

Some tools save results per environment. Go runs a test again if a variable that it read has
changed, and tests that start programs read `PATH`. So if checks are slow every time, see
whether something gives each of your shells another `PATH`.

## Settings that an older trib doesn't know

`trib watch` reads `trib.yaml` from your main branch, and can be an older version than yours.
It refuses a file with a setting that it doesn't know, because it can't tell a typo from
something newer. Work that adds one is handed back, and says which. Either update what runs
`trib watch` first, or say that it can go without the setting until then:

```yaml
optional: [ignore]

ignore: ["*.md"]
```

- A setting of a check, a stage, an adapter or a hook has that in front, without the name of
  the check or stage: `checks.files`, `stages.notice`, `adapters.stacks`, `hooks.broken`.
- `trib status` says what `trib watch` goes without, if it would use that. That ends by itself
  once it runs a version that knows the setting. `trib events` has when it began and ended.
  `trib commit` says the same about the version that you run. `trib status` also says which of
  these settings `trib watch` knows by now, so that you can take them out of `optional`.
- Some settings can't be optional, such as `approval` and `adapters.forge`: work could land that
  should have waited. A version that knows them refuses a file that says otherwise. One that
  doesn't know them can't, so change `trib.yaml` with the version that the setting came with.
- A name in `optional` that the file doesn't set is refused, since it is probably a typo.
- This is about new settings, and not new values of one that is already known.
- Versions from before `optional` refuse any file that has it.

## Evidence

```
Trib-Evidence: test 7bd2433c05623deae98a919d9a4a217b 3.2s linux/amd64 612MB
```

Each line records a pass. After the check name come the key, how long it took,
[where it ran](checks.md#where-a-check-passed) and, if measured, its [peak memory](monitoring.md#how-long-checks-take).
A dash means the platform was unknown. Extra details like `failed=2`, `muted=`
and `via=request` keep their names. TRIB also reads older lines with `passed key=`.

The key is a hash of the check's input files and command, including its
[parameters](setup.md#checks-with-parameters). Rewording, squashing and rebasing can
preserve that key. If the inputs or command change, TRIB needs a pass for
the new key. The key doesn't cover the machine or its tool versions.

Evidence is trusted, not signed: whoever can push to the repository can claim a pass. For
everyone else, trib only believes it in work that it landed itself, with `trib land`. Commits that
got to main in another way have their checks run again, because a pull request from a stranger can
say anything in its messages. That is so for a pull request merged on GitHub, and for what you
push to main yourself.

If only people you trust can get something into main, their evidence can count however it got
there:

```yaml
evidence: anyone
```

An older trib counts all evidence, and needs [`optional: [evidence]`](checks.md#settings-that-an-older-trib-doesnt-know)
to accept that line. A repository without a remote, and `-local`, count all of it too.
[SECURITY.md](https://github.com/getstackit/trib/blob/main/SECURITY.md) has who trib trusts with what.

### Where a check passed

The platform is the operating system and processor of the machine that ran the check. What passes on a
Mac can fail on Linux, so before work lands, and in later stages, trib only counts passes from the
platform that would run the check there: that of the workers that take it, or of the machine that
runs `trib watch` or `trib run`. Otherwise the check runs again.

If the answer of a check can't depend on that, say so, and a pass counts wherever it was:

```yaml
checks:
  format:
    run: test -z "$(gofmt -l .)"
    anywhere: true
```

- `trib evidence -stats` shows how often a check ran again only for this, and how long that took.
  Look there before you set `anywhere`, and set it first where it saves the most.
- If workers of several platforms take a check, a pass from any of those counts.
- `trib commit` skips a check that passed on any platform. Landing decides for itself.
- Evidence without a known platform counts as before.
- It says nothing about what is installed. A check can still pass on one Linux machine and fail on
  another, because of a missing tool for example. [Checks from nothing](checks.md#what-stays-between-runs)
  find that on the machines that decide, once the work has landed.
- An older `trib watch` doesn't know `anywhere`, and needs
  [`optional: [checks.anywhere]`](checks.md#settings-that-an-older-trib-doesnt-know) to accept it.

### Checks that failed first

```
Trib-Evidence: test 7bd2433c05623deae98a919d9a4a217b 3.2s linux/amd64 failed=2
```

`failed=2` says that the check failed twice before it passed on the same files, with the same
command. It still counts as a pass, and nothing is held up. But the check may not be reliable, or
it needed something that the machine didn't have at first.

- `trib times` lists which checks do it most, out of the last 50 times. The page has the same
  behind "Runs that landed".
- A check that did it 3 times in a week is in the inbox on the page, until it hasn't
  for a day. What it printed is there too.
- The [hook](hooks.md#hooks) `flaky` runs a program of yours when it happens.
- It counts tries of `trib commit`, landing, later stages, and checks from nothing. It
  leaves out environments, which can break and recover with the same commit in them.
- It misses some. If main moves between the two tries, the files aren't the same any more, and
  `trib watch` forgets failures when it restarts.

### Evidence that was wrong

A check can pass when it shouldn't, for example thanks to files from an earlier run. That shows
when `trib watch` [checks the commit again from nothing](checks.md#what-stays-between-runs) and it fails,
even after retries.

If a retry passes, trib reports the recovery and keeps the evidence. If no attempt passes,
the evidence stops counting even when the cause is inconclusive. When every failing test also
passed on these inputs, trib withholds blame. A previous recovery of another test in the same
check cannot excuse a new failure. A timeout ends the retries early.

From then on trib doesn't accept that evidence, on any machine that has fetched the answer. If the
same files come back later, with a revert for example, the check runs again from nothing. Once it
passes that way, the evidence counts again, so an outage doesn't spoil it for good.

- `trib events` and the page say that the evidence doesn't count any more, and `trib explain` has
  the output and how to reproduce it.
- The [hook](hooks.md#hooks) `disproved` runs a program of yours when it happens.
- The commit keeps the confidence tags that it has, and can still be promoted. Look at
  `trib status` first.

### Where landing could reuse more evidence

`trib evidence -stats` looks at the last 100 complete landing runs on main.
Use it to find out which checks ran again and why.

```sh
trib evidence -stats -n 200 -since 24h
trib evidence -stats -without 'web/*.css' -without 'web/*.js'
trib evidence -stats -json
```

The estimate at the top uses the current checks, as on the page. Each reused pass
counts for the median time of that check, starting with its first measured run
in the sample. The table includes retired checks too. A batch counts once.
The times are worker time spent on successful checks recorded in landing commits.
Checks can run together, so use `trib bottlenecks` to estimate the wait.

- **Reused** means the landing has no new pass for that check. Checks explicitly
  skipped at landing are left out.
- **Missing** means at least one submitted tip had the same inputs and no tip
  had the matching evidence. Look for places to use `trib commit`. This moves
  work to commit time. The possible savings assume the same landings and inputs.
- **Main** means a single tip differed from the landing. **Batch** means the
  result differed from every tip in a batch. Changes on main can contribute to both.
- **Elsewhere** means it had only passed [on another platform](checks.md#where-a-check-passed).
- **Other** includes a check skipped on the submitted tip, a pass that ran again
  despite recorded evidence, or a key that can't be reproduced.

The agent table counts each submitted tip separately. It uses the first recorded
agent on the landing, or `unknown`, and looks for evidence in the tip's recent
history using the landing's check definitions. This includes inherited passes.
These counts describe the records and make no decision about which passes to trust.

For each changed check, the file list counts differences from the tip with
evidence that differed in the fewest input files. Several files can contribute
to one miss. `-without` estimates the most worker time you could save if **all**
the differences from any proven tip matched the given patterns. Patterns use
Go's `path.Match` on repository paths, so `*` stays within a directory.
This doesn't change the checks or establish that a file is safe to leave out.

The table of checks that ran again though the files they mostly run for hadn't changed
shows which [`files`](checks.md#checking-only-what-a-change-affects) may be too wide. If most runs
of a check had a `*.go` file changed, it counts those that had none and names what had
changed instead. It uses the `files` in `trib.yaml` today, so once a check leaves something
out, the runs for that are no longer counted. What changed is counted against main before the
landing or a tip with evidence, whichever is closest. A single such run isn't shown.

### Would checking the predicted merge help?

`trib commit -shadow` uses the fetch for conflict warnings to predict which
inputs each first-stage check will see at landing. It runs the usual checks
on the staged files. It records input keys and the number of queued changes
affecting each check in separate `Trib-Shadow` trailers. These cannot satisfy
a check. Sampling is off by default, including in this repository.
Use `-shadow` for one commit or set `TRIB_SHADOW=1` to sample by default.

`trib evidence -stats` compares those keys with actual landings. It samples
passes recorded on submitted tips whose inputs still match the original
commit. Missing snapshots, conflicting merges and slow previews can leave
gaps. A preview uses a two-second budget and never waits on another check.

- `latest` merges the staged files onto the fetched target.
- `queue` merges waiting and checking requests in order before the staged files.
- `queue<4` keeps the original inputs if at least four requests changed what
  that check would see.

Only predictions that change the inputs would need an extra check. A match
means the predicted inputs were exactly the ones at landing. Extra agent time
uses the original tip's pass duration, including time for misses. Worker time
is the most that could be saved if those checks passed in time. Each rerun
counts once per policy, even if several tips matched. A known platform
mismatch rules out savings unless the check allows any platform. A match on an already
reused pass saves nothing more. These estimates cover completed landings and
exclude abandoned commits, failures and any change in queue timing.

### Trying one check on the predicted merge

Only enable this in a clone where you trust the people and agents who push
to the repository. The selected check can run their queued code on your
machine with the same access as your own checks. The setting applies to
all worktrees of the clone. To try `static-analysis`, use

```sh
git config --local trib.predict static-analysis
```

`trib commit -shadow` still checks the staged files first. After the selected
check passes locally, it can run once more in a fresh checkout of the
predicted merge while other checks finish. The experiment requires

- a first-stage check with `anywhere: true` and no prerequisite steps
- changed inputs, with fewer than four queued changes affecting that check
- a fresh local pass under 30 seconds and faster than half the median of the
  last 20 available landing times for that check, with at least three observations
- a spare local slot and no waiting work in the shared budget

The extra run stops when the regular checks finish, after half the median,
or after 30 seconds, whichever comes first. It cannot fail the commit. A
pass adds a second `Trib-Evidence` trailer for the exact inputs it checked.
The landing applies the usual evidence rules. A `Trib-Predicted` trailer
records the outcome and time even if the extra check fails or stops.

`trib evidence -stats` reports these attempts separately from the estimates.
Agent time sums the extra command durations on sampled tips. Mean landing
wait runs from handover to landing, so it excludes time spent committing.
A matching pass with no rerun can also have been covered by other evidence.

Use `-shadow=false` to skip both prediction and sampling on a new commit.
To stop running extra checks when sampling, use `git config --local --unset trib.predict`.

### Showing the evidence to other tools

`trib evidence` lists each check that a commit had to pass, and what says that it did. It only
counts passes of that commit, or of the same files in an earlier one.

```sh
trib evidence env/production
trib evidence -in-toto env/production > evidence.jsonl
```

`-in-toto` prints an [in-toto](https://in-toto.io) statement for each pass, one per line, as a
[test result](https://github.com/in-toto/attestation/blob/main/spec/predicates/test-result.md)
about the git commit. The stage, the command and the evidence key are in the annotations. There
is no statement for a check without evidence, so whoever reads them has to know which checks to
expect.

The statements aren't signed. A signature says who exported them, and not that the checks really
ran. With [cosign](https://docs.sigstore.dev), a signed one is checked like this:

```sh
head -n 1 evidence.jsonl > statement.json
cosign attest-blob --key cosign.key --statement statement.json --bundle statement.bundle
cosign verify-blob-attestation --key cosign.pub --bundle statement.bundle \
  --type https://in-toto.io/attestation/test-result/v0.1 \
  --digestAlg gitCommit --digest "$(git rev-parse env/production^{commit})"
```

By default cosign also writes each signature to a public log. The statements have the commands
from trib.yaml in them, so read cosign's own documentation first if those are private.
