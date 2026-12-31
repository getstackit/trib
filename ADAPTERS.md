# Adapters

Write an adapter in any language to connect trib to your tools. It reports facts. trib decides what they mean.

| Seam | trib asks | Without an adapter | There is one for |
|---|---|---|---|
| [Graph](#graph) | which files does each check depend on? | previews without graph advice | Go |
| [Stacks](#stacks) | what does each branch build on? | goes by the commits | Stackit, GitHub |
| [Forge](#forge) | which pull requests are open, and who approved what? | anyone who can push can land | GitHub |
| [Merging](#merging) | can you merge these files, which git can't? | hands the work back | Mergiraf |
| [Deployment](#deployment) | put this commit there | asks a URL what runs, and never deploys | Railway, GitHub's releases |
| [Promotion hooks](#promotion-hooks) | may this commit go to this environment? | goes by its checks | none, write your own |
| [Workers](#workers) | have this many machines ready for checks | uses the ones that connect | one machine, Railway |
| [On-demand workers](#on-demand-workers) | run this check on this commit | uses its workers | GitHub Actions |
| [Secrets](#secrets) | fetch one credential for a check or step | reads a variable on the machine | GitHub Apps |
| [People](#people) | who is this, and what can they do in the repository? | asks for one password | GitHub |
| [Connections](#connections) | let `trib host` into a team's repositories | needs keys made by hand | GitHub |

Use a [hook](doc/src/hooks.md) when main breaks or work comes back, or [a step](doc/src/release-script.md) to deploy by script.

## Installing one

```yaml
adapters:
  stacks: stackit
```

`trib watch -land` looks for `trib-stacks-stackit` on its `PATH`. The image includes the Railway, Stackit and GitHub adapters
except `trib-stacks-github`. Substitute your adapter's name to install it:

```sh
go install github.com/getstackit/trib/adapters/trib-stacks-stackit@main
```

Pass secrets in `TRIB_ADAPTER_` variables. trib hides them from checks, but checks running as the same user could still find them.
Use `-check-user` too.

## Writing one

- **Input and output.** It gets one JSON object on standard input, prints one on standard output, and exits. It runs in a clone of the
  repository. [`adapter/`](https://github.com/getstackit/trib/tree/main/adapter) says what every field means, and does the rest for adapters in Go.
- **If it can't answer,** it says why on standard error and exits with another status than 0. trib shows that, goes on with the last
  answer, and asks again later. Only newer work that may need an [approval](#forge) waits.
- **Give lists even if they are empty.** `{"pulls": []}` says that there are none, and `{}` is no answer. Neither is a word that trib
  doesn't know in `says`, `state` or `kind`.
- **Ignore fields that you don't know.** Refuse another `version`, and any `ask` that you can't answer.
- **Keep stdout and stderr within 64 MiB each.** Exceeding either limit invalidates the answer. On cancellation or timeout,
  trib sends SIGTERM to the process group. Exit within one second, or 15 for [on-demand workers](#on-demand-workers).
- **Be quick.** Work waits while trib asks, and it gives up after 30 seconds unless a seam below says otherwise.

This says whether an adapter keeps to these rules, but not whether its answers are true. Set its variables first. It doesn't deploy or
start anything:

```sh
trib adapter check forge github
```

## Graph

[Choose or write a driver](doc/src/graph.md) for `trib impact -graph`.

```json
{"version":1,"ask":"graph","tree":"efbf2344e42a876e5df073195e17f4491480df42","planned":true,
 "files":["web/style.css"],"checks":[{"name":"web","run":"make web"}]}
```

```json
{"checks":[{"name":"web","files":["Makefile","web/style.css","shared/base.css"],"covers_changes":true}]}
```

## Stacks

```json
{"version": 1, "ask": "stacks", "remote": "origin", "target": "main",
 "branches": ["user-api", "user-model"]}
```

```json
{"branches": [{"name": "user-api", "on": "user-model"}, {"name": "user-model", "on": "main"}]}
```

Leave out branches that the tool doesn't know, and trib goes by their commits. To hold a branch that somebody locked in the tool, say why and
what to do about it, as in `"locked": "it is locked in Stackit. Run stackit unlock on user-api"`.

| | `stackit` | `github` |
|---|---|---|
| Reads | what `stackit submit` pushed | the base of each open pull request |
| Needs | only git | `TRIB_ADAPTER_GITHUB_TOKEN`, which can read pull requests |
| Holds back | branches locked with `stackit lock` | none |
| Lands a stack whole | with one more pull request, by `stackit merge` 0.32 or newer | with its own pull requests |

If the forge adapter is `github` and all your branches have pull requests, you need no adapter for stacks. If you name one, it counts
in place of what the pull requests say. Stackit only publishes what a branch is on with `stackit submit`, so without that, hand over parents first.

### Restacking

For [`land -heal`](doc/src/landing.md#restacking-after-a-failure), the optional `"ask": "restack"` takes `parent`, its corrected
`commit` and `top`. Return `branches` from the first child through `top`, each with `name`, old parent `base`, and tips `before`
and `after`, all commits in full. Add the objects locally without moving refs. To move tracking metadata with a branch,
include `ref` (`refs/<adapter>/metadata/<name>`) and its `old` and `new` object IDs. Fail on conflicts or locks.

### Landing a whole stack

[`trib land --stack`](doc/src/landing.md#landing-a-stack-together) asks the adapter on the machine of whoever runs it, with their login.
Refuse these questions if you can't do that. Each has 5 minutes.

```json
{"version": 1, "ask": "prepare", "remote": "origin", "target": "main", "branch": "user-api"}
```

```json
{"members": [
  {"branch": "user-model", "commit": "1f0aa9c2…", "into": "main", "number": 11, "url": "https://…"},
  {"branch": "user-api", "commit": "5db743e8…", "into": "user-model", "number": 12, "url": "https://…"}],
 "keep": "stack"}
```

1. **Without `plan`,** say what is in the stack, from the bottom up, and change nothing. trib checks the commits and approvals. It hands
   `keep` back as it is, and shows `notes` to the person.
2. **With that answer as `plan`,** prepare the pull requests, so that the forge shows them as merged once the top one is on the
   target. trib may ask this again after an interruption. If it fails, leave things as they were.
3. **For `finish`,** clean up if `landed` is true, and put everything back if it is false. Answer `{"done": true}`.

<!-- not tested: the plan is left out -->

```json
{"version": 1, "ask": "finish", "remote": "origin", "target": "main", "landed": true, "plan": {…}}
```

A tool that makes one more pull request of the whole stack says `"combines": true`, and has it in `combined` once it is there. It may be
nothing but a clean merge of the top member into a commit of the target. Set `"reused": true` when the combined pull request already
existed before this preparation, so abort preserves it and any request that came from another submission.
To go on with one from another machine, trib asks with its `number`
in place of `branch` and `plan`. Answer with the plan that it was made with, even if it is closed by then.

**With GitHub,** the login has to be able to write pull requests. It is `TRIB_ADAPTER_GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or that of
`gh`. The adapter dissolves the stack on GitHub, and makes it again if the work comes back.

## Forge

```json
{"version": 1, "ask": "pulls", "remote": "origin", "target": "main",
 "branches": ["add-report", "user-api"]}
```

```json
{"pulls": [{"branch": "add-report", "into": "main", "number": 12, "title": "Add a report",
  "url": "https://github.com/o/r/pull/12", "author": "bo", "draft": false, "head": "5db743e8…",
  "reviews": [{"by": "ann", "says": "approved", "commit": "5db743e8…"}]}],
 "commit_url": "https://github.com/o/r/commit/{commit}"}
```

- **One pull request for each branch:** the open one into the target, or else the newest open one.
- **`reviews`** has the last word of each person who may change the repository, `approved` or `changes`, and the full hash that they
  looked at. Give the `time` if the forge doesn't know the commit. Leave out comments, programs, and people who can only read. Don't drop
  reviews of older commits, since trib decides whether they count.
- **`stacked`** says that the forge has it in a stack, and won't let its base change.
- **`closed`** can have the newest pull request of branches without an open one, with its `head`, when it `ended`, and whether it was
  `merged`. trib doesn't land that `head` unless it was.

When a project opts in, use these on open pull requests from its repository. Count only people who may change it.

| Field | When to give it |
|---|---|
| `submit` | `true` to queue exactly this `head` once it is approved. Leaving it out later withdraws it |
| `cancelled` | When somebody last asked to take it out. Leave out `submit` until somebody approves it or asks again after that |
| `again` | Last request to land or retry `head` if trib handed it back |

Match land and retry commands to `head`. For time-only commands, look up the branch in `observed`. Require a matching `commit` and a time
from `since` through `observed_at`.

### News from the forge

Whatever arrives at the page's `/hooks/forge` goes to the adapter on the machine that runs `trib serve`, so that trib looks sooner:

```json
{"version": 1, "ask": "news", "headers": {"x-github-event": "push", "x-hub-signature-256": "sha256=…"},
 "body": "eyJyZWYiOiAicmVmcy9oZWFkcy9hZGQtcmVwb3J0In0="}
```

```json
{"news": [{"kind": "pushed", "branch": "add-report"}]}
```

**Check the signature** of `body`, which is in base64, because anyone can send something there. If it isn't from the forge, answer
`{"refused": true}`. The other kind is `pull-changed`, also for reviews and comments. Leave out `branch` if you don't know it, and give an
empty list for anything else.

### Showing progress on the forge

With `trib watch -land -forge-status URL`, trib asks this for each open pull request, and for what became of it:

```json
{"version": 1, "ask": "status", "remote": "origin", "target": "main", "commit": "5db743e8…", "state": "pending",
 "place": "line", "description": "2nd in line", "details": "", "url": "https://trib.example.com/queue"}
```

Answer `{"sent": true}`. The same can come twice. `state` is `pending`, `success`, `failure` or `error`. For a forge that can show more,
`place` is `outside` (not queued), `approval`, `line`, `checks`, `back` (handed back) or `landed`.

### What is in the way

trib asks what on the forge would keep it from landing, for `trib doctor` and `trib status`. It never holds up work:

```json
{"version": 1, "ask": "obstacles", "remote": "origin", "target": "main"}
```

```json
{"obstacles": [{"what": "the ruleset \"checks\" requires a pull request for main", "url": "https://example.com/settings/rules/1", "refuses": true}]}
```

`refuses` means that the forge won't take what trib pushes. Leave it out for what only competes with trib, such as merging by itself. Fail
if you can't tell, since an empty list says that nothing is in the way.

### With GitHub

- **Token.** `TRIB_ADAPTER_GITHUB_TOKEN` is a fine-grained token for the repository with read access to pull requests. To
  [show progress on GitHub](doc/src/landing.md#showing-it-on-github), it also needs write access to commit statuses, or a GitHub App write
  access to checks. For another server, see [GitHub Enterprise](doc/src/monitoring.md#github-enterprise).
- **Webhook.** To hear from GitHub at once, [add one](doc/src/monitoring.md#watching-from-a-server).
- **Limits.** GitHub's 5,000 requests an hour are enough for about 35 branches with a pull request.
- **Forks.** Their pull requests aren't shown, because trib only lands branches of the repository.
- **Approving.** Press "Approve", or write `approve`, `approved` or `/approve` and nothing else in a review or a comment. After `/approve`
  there can be more text. GitHub has no button for your own pull requests, which include those that agents open with your account.
  An agent with your account can write it too, so give agents one of their own to rule that out.
- **Comments right after a push.** A comment counts for what trib had seen on the branch by then, so trib may ask for another
  approval.
- **Rules on GitHub.** If main needs a pull request there, let trib's login bypass that. Leave "Dismiss stale approvals" off, because
  handing work over adds a commit. trib checks that itself.
- **Stacked pull requests** wait until their base is the branch that they land on. GitHub changes it if you delete the branch below once
  that is merged.

## Merging

Git finds a conflict wherever both sides changed the same lines. A tool that knows the language can settle some of those:

```yaml
adapters:
  merge: mergiraf
```

```json
{"version": 1, "ask": "merge", "files": [
  {"path": "api/user.go", "base": "…", "ours": "…", "theirs": "…"}]}
```

```json
{"files": [{"path": "api/user.go", "merged": "…"}]}
```

`ours` is what the target has. Leave out the files that you can't merge for certain, because no person looks at the result. If any is
missing, the work is handed back.

trib still hands back conflicts in these:

- files that one side deleted, renamed or added, and those that aren't text or are over 1 MB
- `trib.yaml`, and what [takes a person's approval](doc/src/landing.md#asking-for-a-persons-approval)
- files that no check sees before the work lands
- hotfixes

`trib conflicts` also shows conflicts that the tool would settle.

**With [Mergiraf](https://mergiraf.org):** put `mergiraf` and `trib-merge-mergiraf` on the `PATH` of your
[workers](doc/src/monitoring.md#running-checks-on-other-machines), or of the machine that runs `trib watch -land` if you have none. The
`trib-worker` image lacks `mergiraf`, so [build your own](doc/src/monitoring.md#for-your-own-project) from it, or run
`cargo install --locked mergiraf`. Then try it there with `trib adapter check merge mergiraf`.

## Deployment

To put commits somewhere with [`trib promote`](doc/src/stages.md#promoting), name an adapter in the stage. `deploy: railway` runs
`trib-deploy-railway`.

```json
{"version": 1, "ask": "deploy", "stage": "production", "commit": "5db743e8…",
 "since": "2026-12-23T21:30:00Z"}
```

```json
{"state": "deploying", "why": "page is building", "url": "https://railway.com/project/…"}
```

- **Answer right away.** trib asks the same every few seconds until `state` is `deployed` or `failed`, for up to 30 minutes, or 5 if
  the adapter only fails.
- **Only start what isn't there or under way.** The next question may come from another process, because trib can be what is being
  deployed.
- **Ignore older failures.** A deployment of that commit that failed before `since` doesn't count.
- **`with`** has what the stage [asks for](doc/src/release-script.md#ask-for-a-version), such as `{"version": "v1.4.0"}`.
- **`jobs`** can list work that this started elsewhere, in every answer: its `worker` (the provider), `name` and `state` (`queued`, `running`,
  `passed`, `failed` or `skipped`), and if known its `step`, `url`, `started` and `ended`. They don't decide when the deployment is done.
- trib believes `deployed` once the stage's `environment` says the same.

It can also say what runs there. trib shows it if that isn't what was promoted:

```json
{"version": 1, "ask": "running", "stage": "production"}
```

```json
{"services": [{"name": "page", "commit": "5db743e8…"}, {"name": "watcher", "commit": "1f0aa9c2…", "held": {"commit": "9496ae46…", "url": "https://…"}}]}
```

`held` is the newest deployment that trib didn't start, if it waits there for a person's approval. With the adapter's name as `environment`, as
in `environment: github-release`, trib asks this instead of a URL. All services then have to run the same commit.

### With GitHub's releases

`trib-deploy-github-release` makes a tag and waits until a workflow of yours that runs for tags has made the release:

```yaml
stages:
  - name: published
    environment: github-release
    deploy: github-release
    asks: [version]
    checks: [installs]
```

- It uses the login of `trib-forge-github`, which needs write access to `contents`. With read access to `actions` too, it notices at once
  if the workflow fails.
- `version` looks like `v1.4.0` or `1.4.0`. After a failure, promote the same commit again with the same one.
- With `asks: [stable_version]`, a new version has to be newer than the latest release, the tag always begins with `v`, and the whole
  workflow has to finish. This needs read access to `actions`.

### With Railway

- `TRIB_ADAPTER_RAILWAY_TOKEN` is a project token for the environment with the stage's name. It can also change variables there.
- `TRIB_ADAPTER_RAILWAY_SERVICES` has the services in the order to deploy them, such as `page,watcher`. Put `trib watch` last.
- For a second environment, add the stage's name to both, in capitals and with `_` for `-`, as in `TRIB_ADAPTER_RAILWAY_TOKEN_STAGING`.
- Connect the services to the repository, and turn off deploying new commits by themselves.
- Don't leave changes staged in Railway. The adapter then can't save the promoted commit, and Railway may go back to an older one when
  somebody changes a setting.

## Promotion hooks

For each name under a stage's [promotion settings](doc/src/stages.md#release-candidates-by-channel), the watcher runs
`trib-hook-<name>`, or the [step](doc/src/releasing.md#ask-somebody-first) of that name:

```json
{"version":1,"event":"promotion","repo":"shop","branch":"main","stage":"production",
 "from":"1f0aa9c2…","commit":"5db743e8…","config":"abe52ce9…"}
```

`from` is what runs there, or empty if unknown, and `config` is the Git blob of `trib.yaml`. Go by these hashes, since the files that are
checked out may be of another commit. Store an approval by all of these fields, so that it doesn't count for anything else.

| Answer | If it is required |
|---|---|
| `{"passed":true,"reason":"QA approved"}` | the commit may go there |
| `{"passed":false,"reason":"Regression in backtest"}` | it may not |
| `{"pending":true,"reason":"Awaiting QA"}` | it waits, and trib asks again after at least 30 seconds |
| anything else, or none within 30 seconds | the same |

A bare `true` or `false` works too. Yes and no are final until another commit runs there or `trib.yaml` changes. Keep secrets out of `reason`,
which goes into Git. An approval never starts a deployment.

## Workers

`trib watch -scale 1-4 -scale-with local` asks `trib-workers-local` for as many [workers](doc/src/monitoring.md#running-checks-on-other-machines)
as there is work for. Set this where `trib watch` runs:

```json
{"version": 1, "ask": "workers", "want": 3}
```

```json
{"have": 2, "why": "the third is still being built"}
```

- Start and stop only what it takes to get there, and answer right away. trib asks again every minute, so replace workers that died.
- Give the workers `TRIB_WORK_PASSWORD`, which the adapter gets.
- Say `"can_drain": true` if workers that you stop can finish their checks. Send them SIGTERM once. trib then also asks for fewer while checks run,
  and otherwise only after 5 idle minutes.

**On one machine:** set `TRIB_ADAPTER_LOCAL_WORKER` to the command for one worker. They keep running when `trib watch` stops. Their logs are
under `trib-workers` in the `.git` directory of the watcher's clone.

**With Railway:** `trib-workers-railway` sets the number of replicas of the service named in `TRIB_ADAPTER_RAILWAY_WORKER`, with the same
`TRIB_ADAPTER_RAILWAY_TOKEN` as for [deployment](#deployment). The service has to run in one region, and keeps at least one replica. Each change
replaces all workers, so under Settings, Deploy, set the draining time to at least the length of the slowest check. From 600 seconds
on, the adapter says `can_drain`.

If you write one for Railway yourself, don't use `railway scale`. It deployed the newest commit of the branch in place of the pinned one.

## On-demand workers

A check with `runs_on: github` runs with `trib-exec-github` instead of on a worker. To set that up, see
[Running checks on GitHub Actions](doc/src/monitoring.md#running-checks-on-github-actions).

```json
{"version": 1, "ask": "exec", "remote": "origin", "target": "main", "kind": "check", "stage": "fast", "check": "integration",
 "commit": "5db743e8…", "ref": "refs/trib/builds/1798560000-k3v9x2ab", "command": "go test ./integration/...",
 "began": "2026-12-29T17:00:00Z", "fresh": false, "limit": 1800, "within": 2700}
```

```json
{"passed": true, "on": "linux/amd64", "queue": 7, "setup": 13, "seconds": 62}
```

- **Run `command`** with `sh -c` at the top of a checkout of `commit`, with `began` in `TRIB_BEGAN`. The commit is on no branch, and `ref` leads
  to it on the remote until you answer. If `fresh` is true, use nothing that earlier runs left.
- **Keep running until there is an answer,** for up to `within` seconds. What you print to standard error is the check's output.
- **On SIGTERM,** stop what you started within 15 seconds, and exit.
- **Only say `"passed": false` if the command itself failed,** because that counts against the work. Add `"late": true` if you stopped it after
  `limit` seconds of running, or `"untold": true` if it exited with status 75, which
  [says that it can't tell](doc/src/checks.md#checks-that-couldnt-tell). For anything else, exit with another status than 0.
- **`on`** is the [platform](doc/src/checks.md#where-a-check-passed) of the machine. Without it, the pass counts everywhere.
- **`queue`, `setup` and `seconds`** are how long it took until there was a machine, until the command started, and to run it.
- **For a step,** `kind` is `step`, and `check` has its name. Start it exactly once. If you can't tell how it went, fail, and a person looks
  before it runs again.
- **`secrets`** lists the names of credentials that the job needs. Check that the job may have them before you supply them there, and
  keep them out of the logs.

## Secrets

The operator names the provider in [TRIB_SECRETS_FILE](doc/src/release-script.md#use-a-secret-provider). `provider: store` runs
`trib-secrets-store`, from an absolute path on `PATH` that others can't write to. Such a name has only lowercase letters and digits, and begins with a letter.

```json
{"version":1,"ask":"secret","ref":"shop/live/upload"}
```

```json
{"value":"example"}
```

It runs from `/`, not in a clone, with only `PATH` and the variables that start with `TRIB_PROVIDER_STORE_`. An answer has up to 64 KiB. trib
throws away what it prints to standard error, and doesn't go on with an older answer if it fails. Keep the provider and its login away
from the user that runs checks.

### GitHub App tokens

`trib-secrets-github` makes tokens that are good for one repository and one hour. A step has to be done with one by then.

1. Install a GitHub App on the repositories, on GitHub.com, with the access to contents that you need.
2. Install the adapter on the machine that runs the step. Set `TRIB_PROVIDER_GITHUB_APP_ID`, and `TRIB_PROVIDER_GITHUB_KEY_FILE` to the
   absolute path of the App's PEM key, which only the account running TRIB can read. Run checks and steps as another account.
3. Name the secrets in `trib.yaml`, as in `secrets: [GITHUB_TOKEN, TAP_TOKEN]`, and say in `TRIB_SECRETS_FILE` what each is. `ref` has the
   installation's ID, the repository's ID, and `read` or `write`:

<!-- not tested: machine policy for the GitHub App provider -->
```yaml
- {name: GITHUB_TOKEN, provider: github, ref: 123/456/write, steps: [publish]}
- {name: TAP_TOKEN, provider: github, ref: 123/789/write, steps: [publish]}
```

## People

`trib serve -people github` runs `trib-people-github` to let people
[sign in to the page](doc/src/monitoring.md#signing-in-with-github).

| `ask` | Asks for | Answer |
|---|---|---|
| `sign-in` | where to send someone, who comes back to `back` with `state` | `tool`, its name, and `url` |
| `signed-in` | who that is, given the `query` that they came back with | `id`, which never changes, and `name` |
| `person` | what the account with that `id` and `name` can do in the repository of `remote` | `can`, which is `nothing`, `read` or `push`, and `public`, which says whether anyone can read it |

- `challenge` and `verifier` are for [PKCE](https://datatracker.ietf.org/doc/html/rfc7636), with SHA-256. trib checks `state` itself.
- trib also asks `sign-in` when it starts, so say there what setting is missing.
- If the name belongs to an account with another `id` now, that person can do `nothing`.
- Don't keep what someone's sign-in gives access to.

## Connections

`trib host -connect github` runs `trib-connect-github` to let a person connect an account on the page.

| `ask` | Asks for | Answer |
|---|---|---|
| `connect` | where to send the person, who comes back to `back` with `state` | `tool`, `action`, `fields`: a form that the browser posts |
| `connected` | what to remember, given the `query` that they came back with | `name`, `manage`, `kept` |
| `repositories` | what the connection reaches | `repositories`, each with `name` and `url` |
| `access` | a login for the repository at `url` | `user`, `password`, `ends`, and optionally `password_file` and `env` |
| `which` | which repository something sent to `hook` is about | `url`, or `refused` if the tool didn't send it |

- Put what you need to remember into `kept`. trib stores it, hands it back, and shows it to nobody.
- `trib host -watch -connect github` stores nothing, and only asks for `access`, without `kept`. Go by variables that begin with
  `TRIB_ADAPTER_LOGIN_` then, which no other program gets.
- `password_file` names a variable that tells the project's other adapters which file has the password, and `env` has more variables for them.
  All begin with `TRIB_ADAPTER_`.

## Fixers

An operator runs `trib fix team` to send an available repair to `trib-fix-team`.
See [Writing a fixer](doc/src/agents.md#writing-a-fixer).

```json
{"version":1,"ask":"fix","target":"main","branch":"catalog","commit":"abc123","request":"abc456",
 "owner":"fix/team/def","until":"2026-12-25T01:00:00Z","card":{"version":1,"kind":"handed-back","why":"test failed"}}
```

```json
{"accepted":true}
```
