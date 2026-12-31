# Promotions, releases and hotfixes

## trib promote

**Preview** what would change in an environment. Without `-from` this does not deploy anything.

```sh
trib promote production
```

Read the candidate, checks and any reasons it can't go out. Name a commit after the stage to preview
that exact version. For tools, use `trib promote -json production`.

**To deploy**, use the command printed by the preview after reviewing it. In
`trib promote -from d5f8ce69 production 5db743e8`, the first commit must still be running and the last is the
version to deploy. If the environment changed, preview again. [Rolling back](../stages.md#promoting) uses the same
command with an older eligible version.

## trib releases

Find the changes that went out with a deployment, when it happened and who requested it.

```sh
trib releases -n 3 production
```

This [history](../stages.md#what-went-out) covers deployments TRIB carried out. To give up a repair claim,
use [`trib release`](queue.md#trib-release).

## trib hotfix

Check whether any emergency fixes are waiting to go out or still need to reach the target branch.

```sh
trib hotfix production
```

To [start a hotfix](../stages.md#hotfixes), add a new branch name, as in `trib hotfix production fix/login`.
TRIB bases it on the deployed version and any pending fixes. Follow the printed checks and questions, then
use `trib land -hotfix production`. A person decides when to promote it.
