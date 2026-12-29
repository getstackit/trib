# Adopt TRIB in an existing repository

You can keep `git commit`, your existing checks and your pull request process.
Start by having TRIB check `main` alongside CI. Once the results agree, try
the merge queue with one branch. Local hooks are optional.

| How you want to work | What developers do | Where checks run |
| --- | --- | --- |
| Try TRIB alongside CI | Merge as usual | The watcher checks `main` after a merge |
| Submit from a clone | Commit as usual, then run `trib land` | The queue runs missing checks on the proposed merge |
| Submit from GitHub | Push, open a PR and get approval | The watcher submits selected PRs and checks the merge |

**Nobody needs to install TRIB locally for the GitHub workflow.** One person
sets up the repository and watcher. Anyone who wants faster feedback can
[connect a pre-commit hook](#reuse-local-checks) later.

## 1. Try your existing checks

Use Linux or macOS with Go and Git 2.38 or newer. This guide follows `main`.
Install the CLI on your setup machine and on the machine that will run the
watcher.

```sh
go install github.com/getstackit/trib@main
trib version
trib help init
```

If your shell can't find `trib`, add Go's binary directory to `PATH`.
The default is `$(go env GOPATH)/bin`. Install mise on each machine that
runs mise checks.

If `trib help init` doesn't list `-dry-run`, you may have a tagged release
or a cached build. To pin the CLI and GitHub adapter to the same revision,
replace `@main` in both install commands with `@` followed by the commit hash.

### Preview the checks

In a clone of your project, start a branch. If your hook already runs
`mise run check`, point TRIB at that task. Keep the task in `mise.toml`.
You don't need a mise plugin.

```sh
git switch -c adopt-trib
trib init -dry-run -mise check
```

The preview shows one check in the first stage of `trib.yaml`.

```yaml
checks:
  check:
    mise: check
stages:
  - name: fast
    checks: [check]
```

Two other starting points are available.

- **Separate checks.** If `check` contains only `depends = ["lint", "test"]`
  and both tasks are defined in the same top-level mise file, try
  `trib init -dry-run -split-mise check`. Each check gets its own checkout.
  Keep tasks together if one needs files the other generates.
  See [projects using mise](setup.md#projects-using-mise).
- **Automatic detection.** Run `trib init -dry-run` to look for checks in
  GitHub Actions and common project tools.

### Save and test the draft

Repeat your chosen command without `-dry-run`. TRIB writes `trib.yaml` and
adds [agent skills](agents.md) where missing. It leaves existing files alone.
Include both `SKILL.md` files in `git add` if you want to share them.

For the single mise task, run the following commands.

```sh
trib init -mise check
git add trib.yaml
trib check
git commit -m "Configure TRIB"
```

Get the configuration onto `main` through your usual review process.
If a check only works in your working directory, include its setup steps and dependencies in the task.
TRIB can't see unstaged files or your local `node_modules`.

## 2. Check main alongside CI

Use a dedicated clone with an `origin` remote that supports atomic pushes.
The watcher needs permission to push its reports and tags.

Give independent branches different stage names. Tags such as `confidence/fast`
belong to the whole repository. If that tag points to a commit outside the
watched branch's first-parent history, the fast stage and checks that depend
on it wait. This can also happen after rewriting the branch. Check which
watcher owns the tag before changing it.

**Review access first.** TRIB trusts people who can push to the repository
to report passing checks. Checks run repository code. Read the
[trust model](https://github.com/getstackit/trib/blob/main/SECURITY.md) and
[isolate checks from credentials](monitoring.md#watching-from-a-server)
before using a shared machine.

Leave the watcher running in that clone.

```sh
trib watch
```

Merge a small change as usual. Run `trib status` in a second terminal.
With the example above, `confidence/fast` should reach the new commit.
Compare the outcome with your existing CI. Plain `trib watch` leaves merging
to your team.

## 3. Try the queue on one branch

Give the watcher permission to update `main`. By default it deletes eligible
remote branches an hour after landing. Preview with `trib cleanup -dry-run`
or set [`cleanup: never`](landing.md#branches-that-landed) in `trib.yaml`
on `main` before turning on the queue.

Stop the first watcher and choose **one** way to run it.

### Submit from a developer clone

If review is required, [configure the forge and approval rules](landing.md#asking-for-a-persons-approval)
first. Open the PR before submission. Without a forge adapter, an open PR
won't hold up a merge.

Start `trib watch -land` in the watcher clone. In your own clone, commit a
change on a topic branch, then submit it from that branch.

```sh
trib land
trib reconcile
```

`trib land` pushes the branch and queues its current tip. **Queued** means
TRIB accepted the request. **Landed** means the merge reached `main`.

### Submit from GitHub

Add this to `trib.yaml` on `main` through your existing process.

```yaml
adapters:
  forge: github
```

Give the watcher a [GitHub token](adapters.md#forge) in
`TRIB_ADAPTER_GITHUB_TOKEN` with read access to pull requests. In the watcher
clone, install and verify the adapter and start with label-based submission.

```sh
go install github.com/getstackit/trib/adapters/trib-forge-github@main
trib adapter check forge github
TRIB_ADAPTER_GITHUB_SUBMIT=label trib watch -land
```

Push a branch to the same repository, open a ready PR directly into `main`,
apply the `trib:land` label and get approval from someone with push access.
TRIB checks the proposed merge and lands it. Leave the merge to TRIB.
Removing the label withdraws the automatic request. Forks, drafts and GitHub
stacks are excluded.

Set `TRIB_ADAPTER_GITHUB_SUBMIT=approved` to submit every eligible approved PR.
Leave it unset for manual submission. Either way, somebody who can push can comment
`/trib land` on a pull request to approve and queue it, `/trib cancel` to take it out
again and `/trib retry` to have another go. See
[all comments](landing.md#asking-for-a-persons-approval). This setting affects every project
using the GitHub adapter in that watcher process.
To require review even for manual submissions, see
[approval rules](landing.md#asking-for-a-persons-approval).

To show on each pull request where it stands, add
`-forge-status https://your-dashboard.example` to the watcher command, with your own
address and no secrets in it. A GitHub App needs write access to checks for that, and a
token write access to commit statuses. The check only passes once the work has landed, so
requiring it before the watcher can push would block the queue.

## Reuse local checks

Run `trib help guard` in a developer clone. If the flags below are missing,
keep your existing hooks and let the queue run the checks until you upgrade.

If you already run `mise run check` in pre-commit, **replace that invocation**
with `trib guard pre-commit` after any steps that stage fixes. TRIB calls
the same task on the staged snapshot. Running both repeats the work.
Run `trib doctor` to check your setup and see advice for pre-commit,
Husky, Lefthook and hk. For example, replace the matching check in
`.pre-commit-config.yaml` with this entry under `repos`.

<!-- not tested: settings of pre-commit -->

```yaml
- repo: local
  hooks:
    - id: trib
      name: TRIB
      language: system
      entry: trib guard pre-commit
      pass_filenames: false
      always_run: true
```

| Who submits the work? | Without a hook manager, run once per clone | With a hook manager |
| --- | --- | --- |
| You run `trib land` in this clone | `trib guard -checks on` | Run `trib guard pre-commit` |
| GitHub or another clone submits | `trib guard -share on` | Also run `trib guard commit-msg "$1"` in the `commit-msg` hook |

The built-in guard also protects `main` from direct pushes. `-checks` leaves
messages unchanged. `trib land` sends matching cached passes
with the request. Look for `request-evidence` in the worker capabilities in
`trib status`. `-share` adds `Trib-Evidence` trailers before Git signs the
commit, so the passes travel with an ordinary push. Anyone who can read the
commit can see those details.

For a quick local check, use `trib guard -only lint on` if you defined a
check named `lint`. The queue runs the rest. You can still use `trib commit` for
[automatic retries](setup.md#running-checks) and conflict warnings.

`trib guard off` removes hooks TRIB installed. Undo edits to managed hooks
in the manager's configuration.

## Verify the result

Run `trib status` to see the queue and `trib evidence confidence/fast` to see
where each check passed on the latest verified commit. If a check runs again,
compare the [inputs and platform](checks.md#evidence) with the proposed merge.
A plain `mise run check` outside TRIB doesn't record a reusable pass.

If a branch comes back, run `trib explain -only BRANCH` with its branch name,
fix the failure and push the change. For manual submission, run `trib land`
again. For automatic submission, get approval on the updated PR.
