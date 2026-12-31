# How releases work

TRIB decides which commit may go where, and keeps a record of what went out. The tools you already have get it there.

## What happens in a release

1. **A commit qualifies.** It has landed and passed the [stage](stages.md) before the destination. You can add
   [an approval or a check by another tool](#ask-somebody-first).
2. **Somebody asks for it,** with `trib promote production` or under **Releases** on the dashboard, after seeing what would change. Or a stage is
   [`automatic`](stages.md#promoting).
3. **Something deploys it:** [a script of yours](release-script.md), [an adapter](adapters/deploy.md), or several in a row.
4. **The app says what it runs,** at the address in the stage's `environment`. The release is only done once that is the new commit.
5. **Checks run there.** `trib releases production` lists what went out.

To go back, promote an older commit that passed. An urgent fix can go [on top of what production runs](stages.md#hotfixes).

[![What went to production by day, with a failed one, a hotfix and one that went back](assets/demos/releases.png)](assets/demos/releases.png)

## Find your setup

| Your release process | What to use |
|---|---|
| The platform deploys whatever lands on main | Only `environment` and checks |
| Railway | [The adapter for it](adapters/deploy.md#with-railway), with `deploy: railway` |
| A tag on GitHub makes the release | [The adapter for that](adapters/deploy.md#with-githubs-releases) |
| Octopus Deploy, Kubernetes, a cloud's command line or a mix | [A script of your own](release-script.md) |
| Make a package, push it to a store, then deploy it | [Two scripts](release-script.md): one makes the package once, the other deploys it to each stage |
| Somebody has to approve it, or another service checks it | [A step that is asked first](#ask-somebody-first) |
| Several test environments or regions in a row | One [stage](stages.md) for each, in order |
| Something before or after, such as a migration | [Another step](release-script.md#several-steps) |
| The app can't say what it runs, but something else knows | [A step that says it](release-script.md#say-what-runs-there) |
| An app store's review, or a rollout that takes hours | [A step that waits](release-script.md#wait-for-something) |
| Test the package itself before it goes anywhere | [A check that needs a step](release-script.md#test-the-package-itself) |
| Every release has a version | [A stage that asks for it](release-script.md#ask-for-a-version) |
| Tell people about failures | [A hook](hooks.md) for `broken` or `handed-back` |

## Ask somebody first

Name [a step](release-script.md) under `promotion`, and TRIB asks it about each commit that is ready for that stage:

```yaml
steps:
  migrate: {run: ops/migrate, secrets: [DATABASE_URL]}
  release: {run: ops/release, secrets: [OCTOPUS_KEY]}
  change-board: {run: ops/change-board, secrets: [BOARD_KEY]}

stages:
  - name: fast
    checks: [test]
  - name: staging
    environment: https://staging.example.com/version
    deploy: [migrate, release]
    checks: [staging-up]
  - name: production
    environment: https://www.example.com/version
    deploy: [migrate, release]
    checks: [production-up]
    promotion:
      required: [change-board]
```

It agrees by ending well, says no by failing, and not yet with exit status 75. What it prints last is the reason that people see. This one
asks a made-up change board:

```sh title="ops/change-board"
#!/bin/sh
case $(curl -fsS -H "x-key: $BOARD_KEY" "https://board.example.com/ticket/$TRIB_COMMIT") in
  approved) echo "the change board approved it" ;;
  rejected) echo "the change board said no"; exit 1 ;;
  *) echo "waiting for the change board"; exit 75 ;;
esac
```

- It also gets `TRIB_STAGE`, and `TRIB_FROM` for the commit that runs there now.
- It has to be safe to run again, since TRIB asks about every 30 seconds until it says yes or no.
- The script of the newest commit on the branch counts, also for an older commit or a hotfix.
- A yes only makes the commit ready. Somebody still has to promote it. Going back asks too.
- Under `advisory` in place of `required`, its answer only shows in the preview.

A name that isn't a step is [a program that you install](adapters/promotion.md) next to `trib watch`.

## What TRIB doesn't do yet

- **It promotes commits, not packages.** [A step](release-script.md#hand-something-on) can say which package belongs to a commit, but you
  can't promote a package that no commit has.
- **Something has to know what runs there,** or TRIB can't tell that a release is done.
- **An adapter has 30 minutes.** Only a step can [have more](release-script.md#wait-for-something).
- **Adapters and installed hooks can read each other's secrets,** since they run where `trib watch` runs. Steps on
  [workers](monitoring.md#running-checks-on-other-machines) have secrets of their own.
- **Apps in one repository share the first stage.** Give each [stages of its own](stages.md) after it. A promotion still lists the changes to all of them.
