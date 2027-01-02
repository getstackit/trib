# Using TRIB with Stackit

Use [Stackit](https://github.com/getstackit/stackit) to manage worktrees, branches and their parents.
Use TRIB to check commits, submit work to the queue and land it. You can also
[land a stack without Stackit](landing.md#landing-a-stack).

## Set up your project

Install `trib-stacks-stackit` on the watcher's path and on machines where you preview or repair stacks.
The [Homebrew package](setup.md#install-the-cli) includes it. For a Go installation from main, run
`go install github.com/getstackit/trib/adapters/trib-stacks-stackit@main`.

Add `stacks: stackit` to the project's `adapters` in `trib.yaml`. Keep any existing adapters.

```yaml
adapters:
  stacks: stackit
```

Run `trib adapter check stacks stackit` in a clone with access to origin. Get the configuration onto main
before relying on the watcher to use it. For [GitHub reviews](landing.md#asking-for-a-persons-approval),
configure the forge adapter too.

## Start a stack

Install Stackit on your development machine. For Claude Code or Codex,
[install both skills](setup.md#install-the-cli). In a fresh clone, start from a clean main branch.
Run `stackit init` once if the clone isn't set up yet.

Suppose you need a catalog API and a page that uses it. Give the task its own worktree.
The example uses Stackit without shell integration. If your shell switches directories on `stackit worktree open catalog`, omit the surrounding `cd`.
The branches in it inherit the optional `catalog` scope.

```sh
stackit worktree create catalog --scope catalog --no-open --no-interactive
cd "$(stackit worktree open catalog)"
stackit create catalog-api --no-interactive
```

Create each branch **before editing**. If you stage changes first, `stackit create` can commit them.
Stage the API files once they're ready and let TRIB record the checks.

```sh
trib commit -wait 90s -m "Expose the catalog API"
```

If the API can land independently and needs no review, run `trib land` now. For stacked review or a combined
landing, wait to submit. Either way, you can start the page immediately.

```sh
stackit create catalog-page --no-interactive
# Edit and stage the page files.
trib commit -wait 90s -m "Show the catalog page"
```

## Publish for review or submit to the queue

- **For stacked pull requests**, preview `stackit submit --dry-run` from the top. When ready to publish,
  `stackit submit` pushes the branches and their parent relationships and opens or updates pull requests.
  Wait for required reviews. Leave merging to TRIB.
- **For separate landings**, submit each branch with `trib land`, parent first. Without published Stackit metadata,
  TRIB can follow Git ancestry until a rewrite separates the branches. Check `trib reconcile catalog-api catalog-page`
  before reporting which landed.
- **For one combined landing**, use Stackit 0.32 or newer. From the top of the published stack, run
  `trib land --stack --dry-run` and review the members. Follow [landing a stack together](landing.md#landing-a-stack-together)
  to submit it once.

## Before rewriting a parent

Switch back to the parent with `stackit checkout catalog-api` and run [`trib impact`](checks.md#previewing-a-change). Local Stackit metadata can reveal children
that still point to an earlier version of the parent. Check their worktrees and which pull requests will need
fresh approval. The watcher sees only [published relationships and locks](adapters/stacks.md#stackit-and-github).
A published `stackit lock` blocks landing. Coordinate with whoever locked the branch.

If TRIB returns `catalog-api` while `catalog-page` is queued, commit the fix on `catalog-api`.
**Before pushing or restacking**, preview `trib land -heal catalog-page -dry-run`.
Check the [conditions for restacking](landing.md#restacking-after-a-failure) before running `trib land -heal catalog-page`.
That command rewrites the dependent branches locally and on origin and resubmits them with the parent.
