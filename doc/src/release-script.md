# Release with your own script

If you can release from a terminal, TRIB can do it when somebody promotes a commit. You name the script as a **step** in `trib.yaml`.

In this example, a shop makes a package, pushes it to a store, and has a server such as Octopus Deploy roll it out. The addresses are made
up, so replace those calls with yours.

## 1. Write the scripts

One makes the package, and leaves its version and digest for the other one in the file `$TRIB_GIVES`:

```sh title="ops/package"
#!/bin/sh
set -eu
version=2026.12.$(echo "$TRIB_COMMIT" | cut -c1-8)
work=$(mktemp -d) && trap 'rm -rf "$work"' EXIT
# An earlier try may have got this far.
if ! curl -fsS -o "$work/package" "$SHOP/store/shop-$version.tgz" 2>/dev/null; then
  tar cz src >"$work/package"
  curl -fsS -o /dev/null -T "$work/package" -H "x-key: $STORE_KEY" "$SHOP/store/shop-$version.tgz"
fi
echo "version=$version" >>"$TRIB_GIVES"
echo "digest=$(sha256sum "$work/package" | cut -d' ' -f1)" >>"$TRIB_GIVES"
```

The other one deploys that package, and ends well once that is done:

```sh title="ops/release"
#!/bin/sh
set -eu
if ! curl -fsS -o /dev/null "$SHOP/releases/$package_version" 2>/dev/null; then
  curl -fsS -o /dev/null -H "x-key: $OCTOPUS_KEY" "$SHOP/releases" -d "{\"version\":\"$package_version\",
    \"package\":\"shop-$package_version.tgz\",\"digest\":\"$package_digest\",\"commit\":\"$TRIB_COMMIT\"}"
fi
id=$(curl -fsS -H "x-key: $OCTOPUS_KEY" "$SHOP/deployments" \
  -d "{\"version\":\"$package_version\",\"env\":\"$TRIB_STAGE\"}")
echo "deployment $id of $package_version is running"
until [ "$(curl -fsS "$SHOP/deployments/$id")" = done ]; do sleep 1; done
```

- A step starts in a fresh checkout of the commit. It gets `TRIB_COMMIT`, `TRIB_STAGE`, `TRIB_FROM` for the commit that ran there before, and
  `TRIB_PROMOTION`, which is different for each promotion.
- **It has to be safe to run again,** since somebody can promote a commit twice or go back to it. So these scripts look for each thing before
  they make it.
- It has to fail if the deployment does, and the last lines it prints should say why. This made-up server only has `done`, so also look for
  what else yours can say.

## 2. Name it in trib.yaml

```yaml
steps:
  package:
    run: ops/package
    gives: [version, digest]
    with: {SHOP: "https://deploy.example.com"}
    secrets: [STORE_KEY]
  release:
    run: ops/release
    needs: [package]
    with: {SHOP: "https://deploy.example.com"}
    secrets: [OCTOPUS_KEY]

stages:
  - name: fast
    checks: [test]
  - name: production
    environment: https://www.example.com/version
    deploy: release
    checks: [production-up]
```

- **`environment`** has to answer with the full hash of the commit that runs there. The release is only done once it does.
- **A step that others need runs once.** Its values are kept for the same command and files, so production gets the very package that staging
  had. Such a step doesn't hear which stage it is for.

## 3. Give a worker the keys

On the machine that runs the step, put `TRIB_SECRET_` in front of the names in `secrets`:

```sh
export TRIB_SECRET_STORE_KEY=... TRIB_SECRET_OCTOPUS_KEY=...
trib work -for http://trib.example.com:7338 -take release=1
```

Only a worker that has all of a step's secrets gets the step, and only the step gets them. Without workers, steps run where `trib watch` does, and that
needs the variables.

- With `-take release=1`, the worker runs no checks. Give it a machine of its own, and connect it only to projects whose release scripts you trust.
- TRIB takes secrets out of what a step prints, but it can't recognize one that was encoded or cut in two.

Then promote:

```
$ trib promote -from d5f8ce69 production 5db743e8
asked for 5db743e8 on production
deploying 5db743e8, asked by Ann: release is running
production runs 5db743e8, and it passed there
```

### Limit access on a machine

To say which steps can have which secret, set `TRIB_SECRETS_FILE` to the absolute path of a file outside the checkout. The account that runs
checks shouldn't be able to read it.

<!-- not tested: TRIB_SECRETS_FILE is machine configuration -->
```yaml
- name: STORE_KEY
  env: LIVE_STORE
  stage: production
  steps: [publish]
  project: shop
```

Only `publish` for `production` in `shop` can have `STORE_KEY` now, and gets the value of `TRIB_SECRET_LIVE_STORE`.

- **Whatever isn't in the file is denied.** With `[]`, nothing gets a secret.
- `project` is the name in `trib host`. Leave it out for a watcher of a single project, or the rule never matches.
- Without `stage`, any stage can have it. With one, a step that stages share can't.
- Use the same rules on all workers of a project, and restart them after a change.
- Update the watcher and the workers first. Older workers ignore the file.

Anyone who can change an allowed step can use its secrets. Keep code that you don't trust on another machine.

### Use a secret provider

A rule can name a program that fetches the secret each time a step runs. This one runs [`trib-secrets-store`](adapters/secrets.md):

<!-- not tested: machine policy for an external provider -->
```yaml
- name: STORE_KEY
  provider: store
  ref: shop/live/upload
  steps: [publish]
  project: shop
```

If it can't be reached, the step fails.

## Hand something on

A step lists what it gives in `gives`, and writes a line with `name=value` for each to `$TRIB_GIVES`.
The steps after it get each one as a variable with the name of the step in front, such as
`$package_digest`. For a step called `web-app` it is `$web_app_digest`.

- A step that leaves out one of them has failed.
- **Everybody who can read the repository can see these values.** Keep large things in your store, and hand on where they are.
- `url` becomes the link to follow the deployment.
- With `files`, commits that change none of those share one package. Don't build the commit into it then, and have
  [a step say what runs there](#say-what-runs-there) by the package.

## Ask for a version

A release can need something that only a person or an agent can say, such as its version.
List the names in `asks`:

```yaml
stages:
  - name: published
    environment: whats-released
    deploy: tag
    asks: [version]
    checks: [installs]
checks:
  installs: ./script/install-latest
steps:
  whats-released: {run: ./script/whats-released, gives: [commit]}
  tag: ./script/tag "$TRIB_ASKED_version"
```

Whoever promotes says each one:

```sh
trib promote -from d5f8ce69 -with version=v1.4.0 published 5db743e8
```

- For releases on GitHub, you may only need [the adapter](adapters/deploy.md#with-githubs-releases) that makes the tag.
- The steps in `deploy` get it as `$TRIB_ASKED_version`, but the steps that they need don't.
- The step has to check it, and fail if it isn't right.
- Each is one line of at most 200 bytes, kept in the repository, so don't put a secret there.
- Update the TRIB that runs `trib watch` first, since an older one refuses a `trib.yaml` with `asks`.

## Test the package itself

A check can need a step too, and gets its values. Give it a stage of its own, before the first one that deploys:

```yaml
checks:
  package-works:
    run: ops/test-package "$SHOP/store/shop-$package_version.tgz" "$package_digest"
    files: [ops/test-package]
    needs: [package]
    with: {SHOP: "https://deploy.example.com"}

stages:
  - name: fast
    checks: [test]
  - name: package
    checks: [package-works]
```

- The later stages get the package that this one tested.
- **The step has to be safe to run again.** If it fails, the stage waits, and TRIB tries it again after 5 minutes, and later up to every hour.
- The check gets none of the step's secrets. It can have its own with `secrets`, if `TRIB_SECRETS_FILE` allows it with `checks`.
- It can't be in the first stage. A hotfix goes out without this check.

## Several steps

`deploy` can be a list. TRIB runs one after the other and stops at the first that fails. Names that aren't steps are
[adapters](adapters/deploy.md):

```yaml
    deploy: [migrate, railway, tell-support]
```

What deploys a commit is what its own `trib.yaml` says, also for an older commit that you go back to. If that didn't say yet how to deploy, TRIB
goes by the newest one.

## Say what runs there

If your app has no address that answers with its commit, `environment` can be a step that asks something else:

<!-- not tested: goes on from the file above -->

```yaml
steps:
  whats-live:
    run: echo "package_version=$(ops/live-version "$TRIB_STAGE")" >>"$TRIB_GIVES"
    gives: [package_version]
    secrets: [OCTOPUS_KEY]

stages:
  - name: production
    environment: whats-live
    checks: [production-up]
    deploy: release
```

- It gives either `commit`, in full, or what a step that deploys there gave. Here that is the `version` of `package`, and TRIB knows which
  commit it released with that. For packages that it didn't release, it can't tell, but you can still promote.
- It has 5 minutes, and runs about every minute. With `-scale`, that keeps one worker running, unless you
  [install the script](#keep-the-script-away-from-the-repository).
- Give the worker `release=2`, since it can't answer with `release=1` while it deploys something.

## Wait for something

A step that can't go on yet, such as for an app store's review, exits with status 75. TRIB runs it again after 15 seconds, and later up to
every 5 minutes. It holds no worker meanwhile.

```sh title="ops/wait-for-review"
#!/bin/sh
case $(curl -fsS "$STORE/review/$TRIB_COMMIT") in
  approved) ;;
  rejected) echo "the store said no"; exit 1 ;;
  *) echo "in review"; exit 75 ;;
esac
```

A step that deploys has 30 minutes, with all of its tries. Set `limit` for more, such as `limit: 72h`.

## Keep the script away from the repository

Whoever can land a change to `ops/release` can use its keys at the next release. If that is too much, let such changes
[wait for an approval](landing.md#asking-for-a-persons-approval), or install the script yourself and name it with `use`:

```yaml
steps:
  release: {use: shop, with: {region: eu}, secrets: [OCTOPUS_KEY]}
```

That runs `trib-step-shop` where `trib watch` runs, which needs its secrets there. With `on: worker` it runs on a worker instead. Its parameters,
and what other steps gave, have `TRIB_WITH_` in front, such as `TRIB_WITH_region`.

## Everything a step can have

| | |
|---|---|
| `run` | A command from the repository. A step that has only this can be written as `release: ops/release` |
| `mise` | [Tasks of mise](setup.md#projects-using-mise) instead |
| `use` | Or an installed program, `trib-step-<name>` |
| `on` | `worker` or `server`. Only `use` can have `server`, and has it if you don't say |
| `with` | Parameters, which are variables for the step |
| `runs_on` | `default` for your workers, or the name of an [on-demand one](monitoring.md#running-steps-there), which has its own secrets and can't give values |
| `secrets` | Names of what only this step gets |
| `gives` | Names of the values that it leaves for others |
| `needs` | Steps that have to be done before it, once for all stages |
| `files` | Patterns for the only files it sees. Without them it sees all |
| `limit` | How long it can take in all. Without it that is 30 minutes, or 5 for a step that only answers something |

## If something goes wrong

| What you see | What to do |
|---|---|
| `release: it failed: …` | It ended with those lines. The log of `trib watch` has more of its output |
| `release waits, because no worker takes release and has OCTOPUS_KEY` | Start a worker that has it, or look for a typo in the name |
| `nobody can tell how it ended` or `trib watch was replaced while release ran` | Check what your deployment tool did, since it could have done its work. Automatic deployments to this stage pause until you promote by hand |
| `package-works: it needs package: it failed: …` | Mend the step. TRIB tries it again |
| `it ended well, but left no digest in $TRIB_GIVES` | Have it write all that `gives` lists |
| `waits until release has ended, which still runs for …` | Wait. Somebody promoted something else, and TRIB lets the running step end first |
| `everything ran, but the environment says that it runs …` | See why the app still answers with another commit. TRIB asks for up to 30 minutes |
| `this version of trib doesn't know the setting "steps"` | Update `trib watch` and the workers first |
