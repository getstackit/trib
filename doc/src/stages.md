# Stages and promotion

## Stages and channels

Stages run in order. Work has to pass the first one to land. Each later one only takes commits that passed the one before, and
never holds up landing, so it can be slow. [Several apps](#several-apps-in-one-repository) can each have stages of their own.

A stage with an `environment` checks a commit where it runs. That is a URL that answers with the full hash of the commit running
there, or [a step](release-script.md#say-what-runs-there) that finds out.

The page calls such a stage a channel, because a version goes out to it: a server such as production, or a published release that
people download. **Releases** lists all channels.

```yaml
stages:
  - name: fast
    checks: [vet, test]
  - name: staging
    environment: https://staging.example.com/version
    checks: [staging-up]
  - name: production
    environment: https://www.example.com/version
    checks: [production-up]
```

trib moves two tags for each:

- `env/staging` is the commit that staging runs, whether or not it works.
- `confidence/staging` is the newest commit that passed there. Stages without an environment have this one too.

A tag says something about one commit only. If staging passed A, skipped B and passed C, you can promote C or go back to A, but not
B: a fix in C might be what made the checks pass.

If a commit shows up while trib is still deploying it, checks for that commit wait until the deployment ends.
For example, a GitHub release can be public while its workflow is still updating the Homebrew formula.

Checks run where `trib watch` or its [workers](monitoring.md#running-checks-on-other-machines) do, so those have to reach the
environment. One that fails there is tried again every 5 minutes.

### Several apps in one repository

With `after`, a stage follows the one that it names instead of the one above it. Give each app's first stage the same one, and
they no longer wait for each other:

```yaml
stages:
  - name: fast
    checks: [web-test, api-test]
  - name: web
    after: fast
    environment: https://www.example.com/version
    checks: [web-up]
  - name: api-staging
    after: fast
    environment: https://staging-api.example.com/version
    checks: [api-staging-up]
  - name: api
    environment: https://api.example.com/version
    checks: [api-up]
```

Here `api` follows `api-staging`, and a web app that is behind or failing holds up neither. `after` has to name a stage further up.

The apps still share the first stage, so a check that fails on main holds up work on all of them. A promotion also lists every
change since the version that runs there, whichever app it is for.

If a project's watcher runs a version of trib from before `after`, update it first. An older one refuses the file, and hands back
work that has it.

## Promoting

`trib promote production` shows what production would get, and changes nothing. It starts with what is worth a look, such as work
without evidence. Name a commit to see that one instead.

[![Production preview with the current and proposed commits, check results and changes](assets/demos/promotion.png)](assets/demos/promotion.png)

You can then deploy that commit the way you do now, and trib checks it there. With an [adapter](adapters/deploy.md) or
[a script of your own](release-script.md), trib deploys it:

```yaml
  - name: production
    environment: https://www.example.com/version
    checks: [production-up]
    deploy: railway
    notice: [deploy, "db/migrations"]   # optional: mention changes to these
```

```
$ trib promote -from d5f8ce69 production 5db743e8
asked for 5db743e8 on production
deploying 5db743e8, asked by Ann: page is building
production runs 5db743e8, and it passed there
```

- `-from` is the commit that you saw running there. If that has changed, trib refuses.
- Only a commit that passed the stage before can go there, or a [hotfix](#hotfixes).
- To go back, name an older commit that passed. The changes it takes away stay on the branch, so the next promotion brings them
  back unless you revert them.
- Anyone who can push refs other than branches can promote, agents too. The machine that runs `trib watch` does the work.
- Don't go back to a version of trib itself from before it could promote.

**On the page,** give `trib watch` its address with `-page https://…` and its password in `TRIB_PASSWORD`. Then everybody with that
password can promote, or, if people [sign in with GitHub](monitoring.md#signing-in-with-github), everybody who can push.

**Automatically.** With `automatic: true` beside `deploy`, trib promotes each commit that passed the stage before, such as to staging.
A deployment that fails is tried up to 3 times. If somebody goes back to an older commit, that stays until a newer one is ready.
Turn off whatever else deploys there.

### Release candidates by channel

To have other tools or people agree before a commit can go somewhere, name [promotion hooks](adapters/promotion.md):

```yaml
  - name: production
    environment: https://www.example.com/version
    checks: [production-up]
    deploy: railway
    promotion:
      required: [backtest, compare-uat, sign-off]
      advisory: [risk]
```

Once a commit passed the stage before, trib asks `trib-hook-sign-off` and the others, which have to be on the watcher's `PATH`. One
can answer that it is pending until somebody signs off elsewhere. Advisory answers only show in the preview.

This also goes for rollbacks and hotfixes, but not for what you deploy without trib.

### What went out

```
$ trib releases production
2026-12-25 18:01  c397ca39 Fail the production check when nothing can land
  runs now, by Ann
  brought 2 changes:
    c397ca39 Fail the production check when nothing can land (Ann)
    bf7ed612 Switch on the production check that waits for a landing (Ann)
```

It shows the last 10, or as many as `-n` says, out of up to 1,000 that trib carried out itself. The page has the same in
**Releases**, under **Release history** of a channel, with the code.

[![What went to production by day, with a failed one, a hotfix and one that went back](assets/demos/releases.png)](assets/demos/releases.png)

## Hotfixes

When production needs a fix and main has more that isn't ready, put the fix on top of what production runs:

```
$ trib hotfix production fix/login
made fix/login off d5f8ce69, which is what production runs
$ trib commit -m "Let people log in again"
$ trib land -hotfix production
landed on trib/hotfix/production as 7c21b0aa, 1m12s after it was handed over
$ trib promote production
```

A person still decides about the last step. Until then nothing else should be promoted, or the hotfix starts over.

A hotfix goes ahead of all other work. It needs the checks of every stage before production that has no environment, or
[what you say](#what-a-hotfix-needs). If there is no time for one, skip it with a reason. It then runs after landing:

```
trib commit -skip test,soak -why "nobody can log in" -m "Let people log in again"
```

**Main needs it too,** or the next promotion would undo it. trib merges it into main right away, and refuses to promote a commit
from main that lacks it. If it conflicts or fails there, `trib status` says so. Then merge it by hand, or write a better fix, with
`Trib-Hotfix: 7c21b0aa` in the commit message. trib takes your word that it does the same, so bring a test along.

`trib hotfix production` lists the hotfixes there are and whether main has them. They need `trib watch`. If that is what broke, deploy
in your usual way.

### What a hotfix needs

```yaml
stages:
  - name: production
    environment: https://www.example.com/version
    checks: [production-up]
    hotfix:
      checks: [fast, { soak: { budget: 1m } }]
      attest:
        - What is broken in production?
        - How did you check that this fixes it?
        - What could it break, and how would we undo it?
```

- `checks` names stages or checks, also with other [parameters](setup.md#checks-with-parameters). A hotfix waits only for these, and
  can't skip them. The rest runs after it landed.
- `attest` has questions for whoever makes the hotfix, often an agent. `trib land -hotfix production` lists them, and takes an
  `-answer` for each. `trib promote` shows the answers to whoever decides.

These are read from the commit that production runs, so a hotfix can't change its own rules.

## Sharing tags

`trib run` and `trib status` use the tags on `origin`, so every machine sees the same. With `-local` they only use yours.

Git doesn't update a tag it already has. To make a plain `git fetch` follow these, run this once in your clone:

```
git config --add remote.origin.fetch '+refs/tags/confidence/*:refs/tags/confidence/*'
git config --add remote.origin.fetch '+refs/tags/env/*:refs/tags/env/*'
```
