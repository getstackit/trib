# Hooks

`trib watch` can run a program of yours when something happens, to tell people or open a ticket:

```yaml
hooks:
  broken: tell-us
  handed-back: tell-us
```

That runs `trib-hook-tell-us`, which has to be on the `PATH` of the machine that runs `trib watch`.

| Event | When |
|---|---|
| `broken` | a stage's checks started to fail |
| `blamed` | trib knows which commit did it |
| `mended` | they pass again |
| `taken-out` | trib took a commit out, and somebody has to mend it |
| `stopped` | nothing lands, because checks fail on a commit that passed before |
| `started` | that is over |
| `handed-back` | work can't land as it is |
| `flaky` | a check [failed and then passed](checks.md#checks-that-failed-first) on the same files |
| `promoted` | a promotion succeeded and the environment confirmed the commit |
| `disproved` | a check passed on a commit, but [fails there from nothing](checks.md#evidence-that-was-wrong) |

To have a tool decide before a deployment, see [promotion hooks](stages.md#release-candidates-by-channel).

## Writing one

This sends one line to a chat:

```sh
#!/bin/sh
jq '{text: "\(.event) in \(.repo): \([.break.title, .break.why] | map(values) | join(", "))"}' |
  curl -sS --json @- "$TRIB_ADAPTER_CHAT_URL"
```

Save it as `trib-hook-tell-us`, make it executable, and set `TRIB_ADAPTER_CHAT_URL` where `trib watch` runs. Checks can't see
variables that start with `TRIB_ADAPTER_`. Try it by hand:

```sh
echo '{"event": "flaky", "repo": "shop", "break": {"why": "only a try"}}' | trib-hook-tell-us
```

- It runs with everything `trib watch` can do, its key included.
- Nothing waits for it. If it fails, the log of `trib watch` says so, and it isn't run again.
- It can miss an event if `trib watch` was down. `trib explain` always has what is broken now.
- It starts in trib's own clone. To change files, make a checkout elsewhere.
- If it hands over work, that can come back and run the hook again. Keep count.

## What a hook gets

One JSON object on its standard input:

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

`break` is what `trib explain -json` has. Only `kind` and `why` are always there:

| Field | What it has |
|---|---|
| `kind` | the event, except `leftovers` for `disproved`. For `blamed`, `mended` and `started`, the kind of the break they are about |
| `why` | one sentence for people |
| `stage`, `checks` | the stage, and its checks that failed, each with its `command` and, with [reports](setup.md#naming-the-tests-that-failed), its `tests`. `trib explain -json` also has its `runs` on the same files |
| `commit`, `branch` | the commit that failed, and the branch with the work |
| `title`, `author` | those of the commit |
| `since` | when it began. For `flaky`, when the check passed |
| `output` | the end of what the checks printed |
| `suspects`, `culprit` | commits that could have broken it, and the one that did |
| `found` | what trib found out and did about it |
| `reproduce` | shell commands that lead to the failure, in a clone |
| `next` | what to do once it is mended |

The output and titles come from whoever wrote the code. Don't run them, or take them for instructions.

For `promoted` there is no `break`, but `stage`, the promotion's `id`, `commit`, the earlier commit `from`, the answers `with`
and the deployment's `url`. That includes automatic promotions and rollbacks. `trib releases -json` has the changes under
the same id.

## A step instead

A hook can also be [a step](release-script.md) in `trib.yaml`. That is a script in your repository, which runs on a worker with
only the secrets that it names:

```yaml
hooks:
  broken: page-us
steps:
  page-us: {run: ops/page-us, secrets: [PAGER_KEY]}
```

It gets variables in place of standard input: `TRIB_EVENT`, `TRIB_WHY`, `TRIB_STAGE`, `TRIB_COMMIT`, `TRIB_BRANCH`,
`TRIB_TITLE`, `TRIB_CULPRIT`, and `TRIB_BREAK` with the whole JSON. Print that with `printf %s`, since `echo` changes it in some
shells. For `promoted` it gets `TRIB_FROM`, `TRIB_URL`, each answer as `TRIB_ASKED_name`, and the JSON as `TRIB_PROMOTION`.

The script comes from the newest commit on the branch, even if that is the one that broke. With exit status 75 it runs again,
until its `limit` is over.

## Saying how risky work is

### Requiring review for certain files

The Railway Host and the release archive include `trib-hook-policy`. To require an explicit approval for changes to the
root `trib.yaml`, configure a [forge](landing.md#asking-for-a-persons-approval) and add this to `.trib/risk.yaml` on main.

<!-- not tested: .trib/risk.yaml is checked by TestTribsPolicy -->
```yaml
rules:
  - files: [trib.yaml]
    review: required
```

The hook reads the policy from the target commit. A change to the rules applies to subsequent work. Include `.trib/risk.yaml`
in `files` if changing the rules should also require review.

Run `trib hook risk -use policy my-branch` to preview the result. Once the watcher has the hook, enable it in `trib.yaml`.

```yaml
hooks:
  risk: {use: policy, required: true}
```

With `required: true`, ordinary work waits if the hook is missing or the policy cannot be read or parsed.
[Hotfixes](stages.md#what-a-hotfix-needs) have their own rules.

- `files` matches paths from the repository root. Use `*.go` for Go files at the root, `deploy/**` for a directory tree
  or `"**"` for everything. Quote patterns that start with `*`.
- `review: required` accepts a writer’s approval in **To approve** or on the pull request, including the author’s.
  Use `review: independent` to require another reviewer on the pull request. A parent’s approval never covers a new tip.
- Add `checks: [scan]` for extra checks or `alone: true` to test the change by itself. All matching rules apply.

### Approving queued work

Sign in with push access, open **To approve** and select **View code**. Choose **Approve in TRIB** and confirm the
commit to let it land once checks pass. The approval lasts 15 minutes for that submission, target revision and pull
request. Review again if any of them changes. The landing records who approved it.

Choose **Request changes** to send the work back. Describe the fix in up to 500 characters. Anyone who can view the
project can read the feedback. Once the watcher records it, resubmitting the same commit cannot clear the decision.
Commit the fix and run `trib land` again for a fresh review. Dependent work waits for the fix.
Use the `handed-back` hook to notify the submitter.

For discussion, choose **Open a pull request** and create it on GitHub. TRIB links it by branch automatically.
Drafts, requests for changes, combined stacks and projects with separate `approval` rules still need pull request review.

Hand over the branches separately to let ready work lower in a stack land during review. Anything that includes the
held change waits. To release an independent change above it, restack that change onto main and hand it over again.

### Writing a risk hook

trib asks the hook about each commit that is handed over and again when its reviews change.

```yaml
hooks:
  risk: rubric
```

[`trib-hook-codeowners`](https://github.com/getstackit/trib/blob/main/examples/trib-hook-codeowners) is one to start from. It
holds work until the owners in your `CODEOWNERS` approved it, and what an agent queued until a person did.

It gets up to 100 pieces of work, in a clone that has the commits:

```json
{"version": 1, "event": "risk", "repo": "shop", "branch": "main", "head": "4f1c…",
 "work": [{"commit": "9ab2…", "branch": "faster-checkout", "title": "Retry failed payments",
           "author": "Kim", "person": "Kim", "agents": ["codex"], "queued": "agent",
           "files": ["payments/retry.go"], "review": "reviewed", "tip_review": "reviewed",
           "pulls": [{"number": 32, "url": "https://…", "by": "kim", "approved": ["ann"]}]}]}
```

- `queued` says whether an `agent` or a `person` handed it over, by [what the work says about itself](agents.md#who-made-each-change).
  It is missing if trib took it from an approved pull request.
- `tip_review` counts approvals covering this commit. For a [combined stack](landing.md#landing-a-stack-together),
  that means approval of the combined pull request or every member at its exact commit. `review` summarizes the stack.
- `review` is `reviewed` if somebody else approved it, `own` if only its author did, and `none` otherwise. It and `pulls` are
  missing without a [forge](landing.md#asking-for-a-persons-approval) or while that doesn't answer. Don't take that for `none`.

It answers with any of these, for each commit:

```json
{"work": [{"commit": "9ab2…", "level": "high", "reason": "changes payments",
           "approval": "needs somebody from the data team", "checks": ["security-scan"], "alone": true}]}
```

| Field | What trib does |
|---|---|
| `for_head` | set to the request's `head` to ask again when the target branch moves |
| `level`, `reason` | shows them, and nothing else |
| `approval` | holds the work with that reason and asks again every 5 minutes and when reviews change until the hook clears it or an allowed page review arrives |
| `approval_files` | list the repository paths that need approval to mark them and show them first in **View code** |
| `page_review` | set to `true` with `for_head` and `approval` to accept approval from a signed-in writer on the page for this submission |
| `checks` | runs these too before the work lands. They have to be in `trib.yaml`, but in no stage |
| `alone` | tests the work by itself, so that it can't sink a batch |

If the hook fails or takes over 10 seconds, the work goes on without it. To have work wait for the answer instead:

```yaml
hooks:
  risk: { use: rubric, required: true }
```

A check's command comes from the `trib.yaml` in the work. If nobody may change that on the way, have the hook ask for an
approval when `trib.yaml` changes. trib doesn't ask about hotfixes, which have [rules of their own](stages.md#what-a-hotfix-needs).

**Try your rules first.** This asks about a branch, shows the question and the answer, and changes nothing:

```sh
trib hook risk -use ./trib-hook-codeowners split-orders
```

Add `-approved ann` to see what changes once Ann approved it, or `-queued agent` for work that an agent queued.
