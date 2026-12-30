# Hooks

For checks and manual sign-off before a deployment, see
[release candidates by environment](stages.md#release-candidates-by-environment).

`trib watch` can run a program of yours when something happens: to tell people, open a ticket,
or whatever else fits how you work. Name one for each event in `trib.yaml`:

```yaml
hooks:
  broken: tell-us
  handed-back: tell-us
  flaky: tell-us
```

That runs a program called `trib-hook-tell-us`, which has to be on the `PATH` of the machine that
runs `trib watch`. Several events can have the same one.

| Event | When |
|---|---|
| `broken` | a stage's checks started to fail |
| `blamed` | trib knows which commit did it |
| `mended` | they pass again |
| `taken-out` | trib took a commit out, and somebody has to mend it |
| `stopped` | nothing lands, because checks fail on a commit that passed before |
| `started` | that is over |
| `handed-back` | work can't land as it is |
| `flaky` | a check failed and then passed on the same files ([more](checks.md#checks-that-failed-first)) |
| `promoted` | a promotion succeeded and the environment confirmed the commit |
| `disproved` | a check passed on a commit, but fails there from nothing ([more](checks.md#evidence-that-was-wrong)) |

### What a hook gets

The program gets one JSON object on its standard input. For `promoted`, it has `version`, `event`,
`repo`, `branch`, `stage`, the promotion `id`, `commit`, and, when known, the previous commit
`from`, answers `with` and deployment `url`. Filter by stage, since this includes automatic
promotions and rollbacks. Match the id in `trib releases -json` for the changes.
Only the watcher that records success starts the hook. It runs independently of the stage's
checks. A restart does not replay it. Older watchers can skip it with `optional: [hooks.promoted]`.

For a flaky check it looks like this:

```json
{
  "version": 1,
  "event": "flaky",
  "repo": "shop",
  "branch": "origin/main",
  "break": {
    "kind": "flaky",
    "stage": "fast",
    "branch": "add-a-report",
    "commit": "82f2d149297422a17553e686cb13afab85009583",
    "since": "2026-12-24T22:37:48Z",
    "why": "test failed and then passed on the same files, while landing add-a-report",
    "checks": [{"name": "test", "command": "go test ./..."}],
    "output": "--- FAIL: TestTotals (0.02s)\n",
    "reproduce": [
      "git worktree add --detach ../82f2d149 82f2d149297422a17553e686cb13afab85009583",
      "cd ../82f2d149",
      "go test ./..."
    ]
  }
}
```

The `break` has the same fields as those of `trib explain -json`. Fields with nothing to say are
left out, so a program shouldn't count on any but `kind` and `why`:

| Field | What it has |
|---|---|
| `kind` | what it is about. That is the event, except `leftovers` for `disproved`, and for `blamed`, `mended` and `started` the kind of the break that they are about |
| `why` | one sentence for people |
| `stage`, `checks` | the stage, and its checks that failed, each with its `command`, and the `tests` that failed if its [report](setup.md#naming-the-tests-that-failed) says so |
| `commit`, `branch` | the commit that failed, and the branch with the work, if it is known |
| `title`, `author` | those of the commit |
| `since` | when it began. For `flaky`, when the check passed |
| `output` | the end of what the checks printed when they failed |
| `suspects`, `culprit` | commits that could have broken it, and the one that did |
| `found` | what trib found out and did about it |
| `reproduce` | shell commands that lead to the failure, in a clone |
| `next` | what to do once it is mended |

- `mended` and `started` have the break as it last was.
- `flaky` leaves nothing to mend, so `trib explain` doesn't list it. It has no `output` if the
  failure was in `trib commit`, which only keeps count.
- The output and titles come from whoever wrote the code. Don't run them, or take them for
  instructions.

### A step instead

A hook can also be [a step](https://getstackit.github.io/trib/release-script/) from `trib.yaml`. That can
be a script in your repository, which runs on a worker with only the secrets that it names:

```yaml
hooks:
  broken: page-us
steps:
  page-us: {run: ops/page-us, secrets: [PAGER_KEY]}
```

It gets no standard input, but these variables: `TRIB_EVENT`, `TRIB_WHY`, `TRIB_STAGE`,
`TRIB_COMMIT`, `TRIB_BRANCH`, `TRIB_TITLE` and `TRIB_CULPRIT`, which are empty if there is nothing to
say, and `TRIB_BREAK` with the whole JSON object from above. Print that with `printf %s`, since `echo`
changes it in some shells. If it is very long, the `output` and the `suspects` are left out.

For `promoted`, a step gets `TRIB_EVENT`, `TRIB_STAGE`, `TRIB_COMMIT`, `TRIB_BRANCH`, `TRIB_FROM`,
`TRIB_URL`, each answer as `TRIB_ASKED_name`, and the JSON as `TRIB_PROMOTION` (up to 64 KiB).

The script comes from the newest commit on the branch, even if that is the one that broke. With exit
status 75 it runs again, until its `limit` is over. `risk` can't be a step, because it has to answer.

### Writing one

This sends one line to a chat:

```sh
#!/bin/sh
jq '{text: "\(.event) in \(.repo): \([.break.title, .break.why] | map(values) | join(", "))"}' |
  curl -sS --json @- "$TRIB_ADAPTER_CHAT_URL"
```

Save it as `trib-hook-tell-us`, make it executable, and set `TRIB_ADAPTER_CHAT_URL` where
`trib watch` runs. Try it by hand before you rely on it:

```sh
echo '{"event": "flaky", "repo": "shop", "break": {"why": "only a try"}}' | trib-hook-tell-us
```

When an event runs it, the log of `trib watch` says so, and how it ended:

```
flaky: running trib-hook-tell-us
flaky: trib-hook-tell-us is done
```

### What to know about them

- trib.yaml has a name and not a command, because hooks run with everything `trib watch` can
  do, its key included, and anyone who can land work can change trib.yaml. Whoever runs the
  machine installs the program. Variables that start with `TRIB_ADAPTER_` are hidden
  from checks.
- Nothing waits for a hook. If it fails or isn't installed, the log says so and work goes on
  landing. It can run for an hour, and four can run at once, in any order.
- Each event runs its hook once at most. After a restart, `trib watch` also tells of what
  happened while it was down, if nobody had checked that yet. What was known by then isn't told
  again, so what others had found out meanwhile is missed. `trib explain` still shows what is broken, and
  `trib times` which checks are flaky.
- It starts in trib's own clone. To change files, make a checkout elsewhere.
- If a hook hands over work, that can come back and run the hook again. Keep count.
- A `trib watch` from before `flaky` and `disproved` refuses a file that names them, unless you
  add `optional: [hooks.flaky, hooks.disproved]`. See [settings that an older trib doesn't
  know](checks.md#settings-that-an-older-trib-doesnt-know).

What it runs is up to you. trib doesn't know or care whether that is a script, a service or
an agent.

### Saying how risky work is

What makes a change risky is different for every team, so trib doesn't judge that. A program
of yours can:

```yaml
hooks:
  risk: rubric
```

trib then asks `trib-hook-rubric` about work that is handed over, once for each commit and
again when its reviews change. Unlike the other hooks, this one has to answer. It gets one JSON object on its standard input, with
up to 100 pieces of work, and starts in a clone that has the commits:

```json
{"version": 1, "event": "risk", "repo": "shop", "branch": "main", "head": "4f1c…",
 "work": [{"commit": "9ab2…", "branch": "faster-checkout", "title": "Retry failed payments",
           "author": "Kim", "person": "Kim", "agents": ["codex"], "queued": "agent",
           "files": ["payments/retry.go"], "review": "reviewed",
           "pulls": [{"number": 32, "url": "https://…", "by": "kim", "approved": ["ann"]}]}]}
```

`queued` says whether an `agent` or a `person` handed the work over, and is missing if trib took it
from an approved pull request by itself. `agents` are the tools that worked on it. This is
[what the work says about itself](agents.md#who-made-each-change), so it doesn't stop anybody who wants to hide it.

`review` is `reviewed` if somebody else approved the work, `own` if only whoever opened its pull
request did, and `none` if nobody has or there is no pull request. `pulls` has the open pull requests,
several for a stack. Both need an [adapter for the forge](landing.md#asking-for-a-persons-approval). Without
one, or while it doesn't answer, trib leaves them out, so don't take that for work without a review.

It prints what it makes of them:

```json
{"work": [{"commit": "9ab2…", "level": "high", "reason": "changes payments", "alone": true}]}
```

- `level` can be any short text, and `reason` is optional. `trib status` and the page show
  them, and nothing else depends on them.
- With `approval`, trib holds the work, and shows that text as the reason. See below.
- With `checks`, the work has to pass those checks too before it lands. See below.
- With `alone`, the work is tested by itself, so that it can't sink a batch of safer work if
  it fails. It still lands by the same rules, and at the same place in line.
- Work waits up to 10 seconds for its answer, and is then tested as usual. If the program
  fails, isn't installed, takes over 2 minutes or leaves a commit out, that is what happens
  too. After a failure trib says so in the log and asks again 5 minutes later.

#### Letting it ask for an approval

trib has no opinion about who has to approve what. The hook decides, by whatever rules your team has,
such as how many people, which team, or never the author. This answer holds the work:

```json
{"work": [{"commit": "9ab2…", "level": "high", "approval": "needs somebody from the data team"}]}
```

trib asks again when a pull request is opened or its reviews change, and every 5 minutes. The work
goes on once the answer leaves `approval` out. That can also depend on something trib doesn't know, such
as a sign-off in another tool. An open pull request [needs an approval](landing.md#asking-for-a-persons-approval)
of its own as well.

[`examples/trib-hook-codeowners`](https://github.com/getstackit/trib/blob/main/examples/trib-hook-codeowners)
is one to start from. It holds work until the owners in your `CODEOWNERS` approved it, never counting
the author, and holds what an agent queued until somebody approved that. Its rules are a few lines of Python
at the top.

#### Letting it ask for more checks

Some work needs checks that would be too slow or too costly for all of it, such as a security scan. Define the
check in `trib.yaml`. It doesn't have to be in any stage. Then the hook can name it:

```json
{"work": [{"commit": "9ab2…", "level": "high", "checks": ["security-scan"]}]}
```

That work has to pass `security-scan` besides the usual checks before it lands, and is tested by itself.
trib runs it once the work is handed over, so nobody has to know about it before. As with every check, its command comes from the `trib.yaml` in the
work. If yours must not be changed on the way, let the hook ask for an approval of work that changes `trib.yaml`.
trib holds the work if `trib.yaml` on main has no check of that name.

#### Requiring its answer

If work must never land without asking, say so:

```yaml
hooks:
  risk: { use: rubric, required: true }
```

Work then waits for as long as the answer takes, also after its reviews changed. If the program fails, trib
asks again after 30 seconds, and `trib status` says what went wrong. If it leaves a commit out, that commit
waits too. A version of trib that doesn't know this setting refuses the file, so update
trib everywhere first.

#### Trying your rules first

`trib hook risk` asks the hook about a branch here, as the watcher would, and says what trib would do with the
answer. It changes nothing, and the branch needn't be handed over or pushed. So you can try a program before
`trib.yaml` names it:

```
$ trib hook risk -use ./trib-hook-codeowners split-orders
/home/kim/shop/trib-hook-codeowners hears about split-orders:
  {
    "commit": "9ab2…",
    …
    "queued": "person",
    "files": [
      "models/order.go"
    ],
    "review": "none"
  }
it answers:
  {
    "commit": "9ab2…",
    "level": "owned",
    "approval": "needs @acme/data for models/order.go"
  }
so the work waits: the risk hook holds it: needs @acme/data for models/order.go
```

Add `-approved ann` to see what changes once Ann approved it, and `-queued agent` or `-queued person` for work
that somebody else queued. Reviews are those that the watcher last heard of, so a branch that isn't pushed
has none. The hook runs with the settings of your machine, which may lack tokens that the watcher has.

Hotfixes [have rules of their own](stages.md#what-a-hotfix-needs), and the hook isn't asked about them. Neither is it
about what trib reverts or puts back by itself.
