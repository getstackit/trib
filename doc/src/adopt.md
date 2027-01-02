# Adopt TRIB in an existing repository

Have TRIB check `main` alongside your CI first. Once the results agree, try the merge queue with one branch. You can keep `git commit` and your
pull requests:

| How you want to work | What developers do | Where checks run |
| --- | --- | --- |
| Alongside CI | Merge as usual | The watcher checks `main` after a merge |
| Submit from a clone | Commit as usual, then run `trib land` | The queue runs what has no pass on the proposed merge |
| Submit from GitHub | Open a pull request and get approval. They don't need TRIB | The same |

## Try checks on your own

If the project has no `trib.yaml`, try its checks without adding files to the project:

```sh
trib init -local
# Review the commands in the file it names.
trib check
```

Use `trib commit -m "…"` on staged changes. With private checks, TRIB keeps passes out of commit messages and
doesn't announce your branch. Push and open pull requests as usual. Leave `trib land` for a shared queue.

All worktrees of this clone use the same private file. Run `trib init` again to remove it or choose **Share my checks
with the team** to copy it to `trib.yaml` for review. Check for secrets and machine-specific paths before you stage
the project file. Once staged, it takes precedence over the private file.

## 1. Try your existing checks

[Install the CLI](setup.md#install-the-cli) on your machine and on the one that will run the watcher.
If you use Claude Code or Codex, run [`trib agent install`](agents.md#from-an-agent) on your development machine.

Preview the project settings on a new branch.

```sh
git switch -c adopt-trib
trib init -dry-run
```

It finds checks in GitHub Actions and in common project tools. If you have a mise task that runs them all, use that instead, as in
`trib init -dry-run -mise check`:

```yaml
checks:
  check:
    mise: check
stages:
  - name: fast
    checks: [check]
```

If that task only lists others, as in `depends = ["lint", "test"]`, `trib init -split-mise check` makes a check of each. Keep them
[together](setup.md#projects-using-mise) if one needs files that the other makes.

Run your command without `-dry-run` and try the checks. To share the [skill](agents.md) with your team,
stage the skill files alongside `trib.yaml` before committing.

```sh
trib init -mise check
git add trib.yaml
trib check
git commit -m "Configure TRIB"
```

A check that only works in your own folder may need a file that isn't staged, or tools such as `node_modules`. Have the check install them.
Get the changes onto `main` the way you usually do.

## 2. Check main alongside CI

**Decide who has access first.** TRIB trusts everybody who can push, and checks run code from the repository. Read the
[trust model](https://github.com/getstackit/trib/blob/main/SECURITY.md), and [keep credentials away from checks](monitoring.md#watching-from-a-server)
on a shared machine.

The remote has to be called `origin`, support atomic pushes, and let the watcher push tags. Leave this running in
your checkout to have TRIB [manage a separate repository](cli/services.md#trib-watch) for the watcher.

```sh
trib watch -managed
```

On a server with a dedicated clone, use `trib watch` there instead.

Merge a small change as usual, and look at `trib status`. `confidence/fast` should get to the new commit. Compare that with your CI. Plain
`trib watch` never merges anything.

If you watch several branches, give their stages different names, since a tag like `confidence/fast` is for the whole repository.

## 3. Try the queue on one branch

1. Let the watcher push to `main`.
2. Decide what happens to branches that landed. TRIB deletes them on the remote after an hour, also those that landed earlier.
   `trib cleanup -dry-run` shows which, and [`cleanup: never`](landing.md#branches-that-landed) in `trib.yaml` on `main` keeps them.
3. Stop the first watcher, and pick one of these ways.

### Submit from a developer clone

Start `trib watch -managed -land` in your checkout or `trib watch -land` in the dedicated clone.
Commit something on a branch in your checkout and hand it over.

```sh
trib land
trib reconcile
```

`trib reconcile` says when it has landed on `main`. An open pull request only holds work up if you
[set up approvals](landing.md#asking-for-a-persons-approval).

### Submit from GitHub

1. Add this to `trib.yaml` on `main`:

    ```yaml
    adapters:
      forge: github
    ```

2. In the watcher's clone, set `TRIB_ADAPTER_GITHUB_TOKEN` to a [token](adapters/forge.md#with-github) that can read pull requests. Then start it
   like this:

    ```sh
    go install github.com/getstackit/trib/adapters/trib-forge-github@main
    trib adapter check forge github
    TRIB_ADAPTER_GITHUB_SUBMIT=label trib watch -land
    ```

3. Open a pull request into `main` from a branch of the same repository, give it the label `trib:land`, and have somebody who can push
   approve it. Leave the merge to TRIB.

You can also have it queue every approved pull request, [use comments](landing.md#submitting-from-github), or
[show on GitHub where work stands](landing.md#showing-it-on-github).

## Reuse local checks

Checks that pass in a developer's clone don't have to run again in the queue. [Git's hooks can run them](landing.md#using-git-commit) on
`git commit`. This needs TRIB in that clone:

| Who submits the work? | Without a hook manager, run once per clone | With a hook manager |
| --- | --- | --- |
| You run `trib land` in this clone | `trib guard -checks on` | Run `trib guard pre-commit` |
| GitHub or another clone submits | `trib guard -share on` | Also run `trib guard commit-msg "$1"` in the `commit-msg` hook |

If your hook runs `mise run check` now, replace that, and put TRIB after what stages fixes. A pass of `mise run check` by itself doesn't
count. `trib doctor` has advice for pre-commit, Husky, Lefthook and hk. For pre-commit, add this under `repos`:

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

## Verify the result

`trib evidence confidence/fast` shows where each check passed. If one runs again and you didn't expect that, compare its
[inputs and platform](checks.md#evidence) with the proposed merge.

If a branch comes back, see [Recover from failures](recovery.md).
