# Repairs and queue controls

## trib explain

Find out why a branch came back or a check broke on the target. Without a filter you get every current failure.

```sh
trib explain -only cart
```

Read the output and review the reproduction commands before running them. [Repair the branch](../recovery.md#a-branch-came-back)
at the merge that failed. For an agent, `trib explain -compact -only cart` returns a JSON array. If `truncated` is true,
request the full report with `-json` instead.

## trib failures

See who has each [repair](../recovery.md#sharing-repairs) and when their claim expires. Use this after a connection
failure to check whether your claim went through.

```sh
trib failures -json
```

Match the request ID as well as the branch. A second handover of the same commit can have a different owner.

## trib claim

Reserve a returned branch while you investigate it. Repeat with the same identity to renew the claim.

```sh
trib claim -by session-42 -for 1h cart
```

To pick up any available check failure or conflict, use `trib claim -next` instead of naming a branch.
Exit 1 can mean none is available. A claim gives no permission to rewrite someone's branch.

## trib release

Give up a **repair claim** before it expires. Use the identity you claimed it with.

```sh
trib release -by session-42 cart
```

Someone else can take over. To look up deployments, use [`trib releases`](releases.md#trib-releases).

## trib prioritize

At a person's request, move a branch and its dependencies to the front. The usual checks and approvals still apply.

```sh
trib prioritize -by "Ann" \
  -why "Unblock checkout" cart
```

Use `trib prioritize -undo cart` to [restore the usual order](../landing.md#putting-a-change-first).

## trib pause

At a person's request, stop ordinary landings while still accepting submissions. An active landing may finish.
Hotfixes can still go through.

```sh
trib pause -by "Ann" -why "Moving the database"
```

To **drain** the queue, use `-new` instead. To stop both intake and landing, combine `-new -landing`.
See [pausing the queue](../landing.md#pausing-the-queue).

## trib resume

At a person's request, reopen the queue. Without flags this ends both kinds of pause. Use `-landing` to let
queued work land while leaving a pause on new submissions in place. Use `-new` to reopen submissions alone.

```sh
trib resume -landing -by "Ann"
```

## trib cleanup

Preview the remote branches the watcher would delete, which ones it will keep and why.

```sh
trib cleanup -dry-run
```

`-dry-run` is required. The watcher handles [deletion after landing](../landing.md#branches-that-landed).
