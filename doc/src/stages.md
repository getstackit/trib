# Stages and promotion

## Stages and environments

Stages run in order. The first one checks the newest commit on the branch, and is
what work has to pass to land. Each later stage only takes commits that passed the
one before it, so it can be slower. `trib watch` follows them all, and the later
ones never hold up landing: checks on this machine run one at a time, and give way to work
that wants to land. After giving way for 10 minutes, a check runs next to it.
[Workers](monitoring.md#running-checks-on-other-machines) don't share a machine between the two either.

A stage can check a commit where it runs, instead of its files. Give it an
`environment`: a URL that answers with the full hash of the commit running there, or
[a step](https://getstackit.github.io/trib/release-script/#say-what-runs-there) that finds out.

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

trib asks each environment what it runs and moves two tags:

- `env/staging` is the commit staging runs, whether or not it works.
- `confidence/staging` is the newest commit that passed its checks there.

A confidence tag tells you about one commit. Suppose staging passed A, skipped
B and then passed C. You can promote C or go back to A if trib recorded its
pass. B stays ineligible even though C contains it. A fix in C might be what
made the checks pass.

If staging deploys whatever lands on main, promoting a commit goes like this:

```
$ trib status
staging: running 5db743e8, which passed

production: running d5f8ce69, which passed
  5db743e8 passed staging and is 2 commits newer
```

Then deploy 5db743e8 to production in your usual way, or have trib do it (see below), and
trib checks it there too.

An environment can run a commit that hasn't passed the stage before yet, such as when
staging deploys main right away and a slower stage comes before it. trib checks it there at
once, and remembers a pass. `confidence/staging` only moves to that commit once it has passed
the stage before too, even if staging runs something newer by then. A commit that the stage
before skipped can't pass, and isn't checked.

Checks run on the machine that runs `trib watch`, so they have to be able to reach
the environment. A check that fails is tried again every 5 minutes, since an
environment can recover without a new commit.

### Release candidates by environment

A commit is a release candidate for an environment when it meets that environment's
requirements. The same commit can be ready for UAT while production still needs a
comparison run and a person's approval. List environments in order, for example
dev, QA, UAT, production. A stage like fast or soak with no `environment` moves
a confidence tag and adds a requirement along the way.

Give a destination its own [promotion hooks](adapters.md#promotion-hooks) to ask
your team's tools about a commit before deploying it. Each required hook must pass.
Advisory answers appear in the preview and leave the decision to whoever promotes.

```yaml
  - name: production
    environment: https://www.example.com/version
    checks: [production-up]
    deploy: railway
    promotion:
      required: [backtest, compare-uat, sign-off]
      advisory: [risk]
```

Here the watcher asks `trib-hook-sign-off` for a decision once the commit has passed
the preceding stage. The hook can return pending until someone approves or declines
in your team's review tool. An expensive check can start then, or its hook can look
up a result your CI prepared earlier. `production-up` runs after deployment.

Deploy a watcher that understands `promotion` before adding the setting. Install
the programs on its PATH. The watcher enforces the requirements for deployments
through trib, including rollbacks and hotfixes. An environment deployed outside
trib needs its own enforcement.

### Promoting

`trib promote production` shows what production would get if it ran the newest commit that
passed the stage before: each piece of work, who made it, and which checks passed where. It
starts with what is worth a look, such as work that was reverted on the way or has no
evidence. It changes nothing. Name a commit to see that one instead, and add `-json` for a
tool.

In this sample preview, the candidate passed staging. A Dockerfile change and a
change with missing evidence are marked as worth a look. Select **View all code**
to inspect the files before deciding whether to promote.

[![Production preview with the current and proposed commits, check results and changes](assets/demos/promotion.png)](assets/demos/promotion.png)

The preview and the page show what the previous stage knows about each
commit. In JSON, `verification` and `choices[].verification` describe that stage.
For the selected commit, `candidate` says whether it qualifies for this destination.
See `hooks` for individual answers and `refused` for what blocks promotion.

| Status | What the previous stage recorded | Can it be promoted? |
|---|---|---|
| `verified` | A pass for this commit | Yes, if the other requirements hold |
| `superseded` | A pass for a newer commit and none for this one | No |
| `unverified` | No pass for this commit or a newer one on the branch | No |

A missing record can mean that the stage skipped this commit, failed on it,
or ran before trib kept history. A stage can still reuse check evidence and
carry a pass over changes to ignored files. The stage must record the resulting
commit as verified. Both the client and the watcher check eligibility.

With an adapter for where you deploy, or [a script of your own](release-script.md), trib
also does it:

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

- `-from` is the commit that you saw running there. If something else runs there by the time
  trib gets to it, trib refuses, because that isn't what you looked at.
- Only a commit that main has been at, and that has passed the stage before, can go there, or
  a [hotfix](stages.md#hotfixes).
  What becomes ready while you look isn't included.
- To go back, use the same command with an older verified commit. The preview
  shows what it would take away. If production never verified that commit,
  trib checks it when it runs there and keeps the newer confidence tag in place.
- The machine that runs `trib watch` does the work, and the request reaches it through the
  repository. So you need no access to where things run, but you do need to be able to push refs
  other than branches. `trib status` says how it goes, and [`trib releases`](stages.md#what-went-out) what went
  out before.
- If a service there runs something that nobody promoted, as after a change to its settings,
  `trib status` and the page say so. The page has a button that puts the promoted version back, and
  `trib status` the command for it. They also show a deployment that something else started and that
  waits for a person where you deploy, if the adapter can tell.
- Anyone who can push that can promote, agents too, and the name is the one in their git
  settings.

For an environment that nobody has to decide about, such as staging, add `automatic: true` beside
`deploy`. trib then promotes each commit there once it passed the stage before, one deployment at a
time, so on a busy branch it goes straight to the newest. Leave it out for production if people
decide about that.

- If a deployment fails, trib tries that commit again after 5 minutes, up to 3 times in all.
- If somebody goes back to an older commit, it stays there until a newer one is ready.
- Have nothing else deploy there. A cloud that follows the branch by itself would be faster than the
  stage before, or may hold what an app pushed until a person approves it.
- Versions of trib that don't know the setting can go on without it: list `stages.automatic` under
  `optional` until the one that watches knows it.

The links at the top of the page open a section beside the river, or over it on a phone:
**History** is what landed, **Environments** what runs where, **Speed** how long work takes and
**Workers** what checks run on. **River** closes them.

Choose **Environments** to see where each version runs, with the
last destination at the top. This includes environments deployed outside trib. Open **Checks**
to see what trib checked there and what has to pass before a commit can go there. For example,
a soak test between staging and production appears under production’s requirements. A stage
may already be checking something newer. Choose **Review candidate** to see the evidence for
the particular commit you would deploy.

The page has this at the top, under "Promote to production": what is ready from main and what is
ready as a hotfix, each with its own button, and what newer commits still wait for. A button shows
the same as above first, with every changed line. If the newest version has something that should
wait, **Release another version instead** has the earlier ones that are ready too.

**Roll back** starts from what ran there before, with how long each version did. Its review shows
what going back takes away. Those changes stay on the branch, so the next release brings back
whatever isn't reverted there.

**Environments** has what [went out](stages.md#what-went-out) before, under **Releases**. To let people promote from it too, give
`trib watch` its address with `-page https://…` and its password in `TRIB_PASSWORD`. Then
everybody with that password can promote, and trib notes the user name they gave. If people
[sign in with GitHub](monitoring.md#signing-in-with-github), only those who can push can promote, and trib notes
their account. The page
still can't write to the repository: `trib watch` asks it what people decided.

What was promoted before trib could do this can't promote anything itself. So don't put trib
back to such a version with trib.

### What went out

`trib releases production` lists what trib put there, newest first: when, who promoted it, and
each change that came with it.

```
$ trib releases production
2026-12-25 18:01  c397ca39 Fail the production check when nothing can land
  runs now, by Ann
  brought 2 changes:
    c397ca39 Fail the production check when nothing can land (Ann)
    bf7ed612 Switch on the production check that waits for a landing (Ann)
```

- A release is compared with what ran before it. So a rollback has what it took away, and work
  that got there first as a hotfix says so when it comes again with the branch.
- Deployments that failed are listed. Promotions that trib refused aren't, since they never
  got that far.
- It shows the last 10, or as many as you say with `-n`. `-json` also has the files.
- trib keeps up to 1,000 promotions of each stage, in `refs/trib/promote/done/`. It only knows of
  those that it carried out itself.

The page has the same in **Environments**, under **Releases**, and shows the diff of each.
Its address stays about that list, so you can send it to somebody.

[![Releases to production by day, with a failed one, a hotfix and one that went back](assets/demos/releases.png)](assets/demos/releases.png)

### Hotfixes

When production needs a fix now, main may have a lot more that isn't ready. A hotfix goes on
top of what production runs, and brings nothing else:

```
$ trib hotfix production fix/login
made fix/login off d5f8ce69, which is what production runs
$ trib commit -m "Let people log in again"
$ trib land -hotfix production
landed on trib/hotfix/production as 7c21b0aa, 1m12s after it was handed over
$ trib promote production
```

`trib watch -land` lands it on `trib/hotfix/production`, a branch that it makes when the first
hotfix comes. More hotfixes go on top of each other there. They need the checks of all
stages before production, except for those of stages with an environment, such as staging,
which never run a hotfix. You can [ask for less, or for more](stages.md#what-a-hotfix-needs). An open pull request holds a hotfix like any other work.
`trib promote production` then proposes the newest hotfix, and a person still decides. The page
lists it beside what is ready from main.

To show a hotfix on the page before there is anything to push, run `trib start` on its branch.
That and `trib commit` put a `Trib-Hotfix-For: production` trailer in the commits of a branch that
`trib hotfix` made. It only says what the work is, and changes nothing about how it lands.

If there is no time for a check, a hotfix can skip it, with the reason:

```
trib commit -skip test,soak -why "nobody can log in" -m "Let people log in again"
```

That puts `Trib-Skip` and `Trib-Skip-Reason` trailers in the commit, which you can also write
by hand. They only count on the hotfix branch. trib runs the skipped checks once the hotfix has
landed there, without holding it up, and `trib status` and `trib promote` say how they did.

With workers, the checks of a hotfix get the next one that has room, before any other work.

Main needs every hotfix too, or the next promotion would undo it:

- trib merges each one into main as soon as it lands, first in the queue and with all of main's
  checks.
- If it conflicts or fails there, `trib status` says so. Merge it into a branch off main by
  hand, or write a better fix there, with the trailer `Trib-Hotfix: 7c21b0aa` in its commit
  message. Land that as usual.
- Until main has a hotfix in one of these ways, and that wasn't reverted or quarantined since,
  trib refuses to promote a commit from main that lacks it. It takes your word that a commit
  with the trailer does the same. A test that comes with the hotfix, and goes to main as
  well, is better proof.
- Someone who resolves a conflict can leave out what the hotfix changed, and git still says that
  main has it. If lines that it added next to each other are all missing, `trib promote` and the
  page say so under what is worth a look, and you can go ahead anyway. A commit with the trailer
  says that it is on purpose. trib only looks for added lines, so it can't notice everything.

A hotfix is checked on top of what production runs, so promoting something else in the meantime
makes it start over. The page and `trib promote` say so while one is being checked.

Once production runs a commit from main again, the hotfix branch is gone. Going back to what
production ran before takes a hotfix away, and `trib promote` warns about that. If that was an
earlier hotfix, the branch goes back to it too. `trib hotfix
production` shows the hotfixes there are and whether main has them.

#### What a hotfix needs

A stage with an environment can have rules for its hotfixes:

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

- `checks` names stages, single checks, or checks with other
  [parameters](setup.md#checks-with-parameters). A hotfix waits only for those, and can't skip them.
  The rest runs once it has landed, and gives way to other work. `trib promote` says how that
  went. Without `checks`, a hotfix needs all of them, and can skip some as above.
- `attest` has questions for whoever makes the hotfix, often an agent. `trib land -hotfix
  production` lists them and doesn't go on without an answer to each:

  ```
  trib land -hotfix production -answer "Nobody can log in" -answer "Logged in with it" \
    -answer "Only the login page. Go back to d5f8ce69"
  ```

  The answers are in the commit on the hotfix branch, with who gave them, and `trib promote`
  shows them to whoever decides. They are somebody's word and no proof, so ask for checks as
  well. New commits need new answers, and handing over the same ones again doesn't.

The rules are those of the commit from main that production runs or that its hotfixes are on
top of. So a hotfix can't change them for itself, and new rules count once a commit that has
them is promoted.

Hotfixes go through `trib watch`, so they need it to work. If that is what broke, deploy in your
usual way.

## Sharing tags

If the repository has a remote named `origin`, `trib run` and `trib status` work
on origin's branch and use origin's tags, so every machine sees the same state.
`trib run` pushes the tag it moves. When two machines race, the newer verified
commit wins. Pass `-local` to use only your own branch and tags. The next run
without `-local` replaces them with origin's.

When a confidence tag moves, trib saves its previous target in
`refs/trib/passes/<stage>` in the same atomic push. A rollback that passes
for the first time adds a record there too. Give the watcher permission to
write those refs and use a remote that supports atomic pushes. Trust anyone
who can write the history as you would someone who can move the tags.

Upgrade the watcher first. Existing confidence tags count immediately.
Earlier passes that left no record cannot be reconstructed from commit
order or timings. Check your intended rollback target with
`trib promote production <commit>` before deploying. If its pass is missing,
choose a recorded release or submit a revert through the usual checks.

git by itself won't update a tag it already has. To make a plain `git fetch`
follow them too, run this once in your clone:

```
git config --add remote.origin.fetch '+refs/tags/confidence/*:refs/tags/confidence/*'
git config --add remote.origin.fetch '+refs/tags/env/*:refs/tags/env/*'
```
