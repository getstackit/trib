# Add a project to a running TRIB

This adds one more repository to a watcher that looks after [several](monitoring.md#several-projects), without holding up the others. Only share workers
between projects whose contributors trust each other. If you use [worker pools](railway.md#separate-worker-pools), add the
same `name=address` to the right pool when you update the watcher.

## 1. Let the watcher's GitHub App in

In the settings of the app that the watcher logs in with, choose **Install App** and add the repository. A private app can only be
installed on repositories of the account that owns it.

If people sign in to the page with GitHub, install the sign-in app on the repository too, or nobody sees the project.

## 2. Name the project

Add it to `TRIB_PROJECTS` for the watcher and for the page, in the same order:

```sh
TRIB_PROJECTS="one=https://github.com/you/one.git two=https://github.com/you/two.git"
```

Keep the first one first, since links without a project's name lead to it. Nothing happens to the new repository until it has a `trib.yaml`
on main.

## 3. Write trib.yaml on a branch

```sh
trib init -shared -dry-run
```

This drafts it from the project's CI, for workers that have mise and Git but none of the project's tools. Without `-dry-run` it writes
that, and scripts that install the tools and start a throwaway Postgres. It says which tools `mise.toml` lacks, and which checks it
left out because they need another service. Pin tools that say `latest`.

Look after these yourself:

- **Time limits inside a command,** such as `golangci-lint run --timeout`. The first run has empty caches and shares the CPUs, so expect
  several times what it takes on your machine.
- **Git identity and accounts.** The user that runs checks has none. A test that commits has to bring a name and an email address.
- **Memory.** `trib check` prints what each check uses. A worker has little, so limit the heavy ones.

Then try the checks:

```sh
git add trib.yaml mise.toml scripts
trib check
```

If the repository has a copy of TRIB's skill, or pins TRIB in `mise.toml`, use the version that the watcher runs, or an older one.

## 4. Let the app land work

GitHub refuses a push to a protected branch unless the app may bypass the rule. Look in **Settings**, under **Rulesets** and **Branches**,
for anything that covers `main`:

- Put rules that require checks or pull requests in a ruleset with the watcher's app on its **bypass list**.
- Put rules against deleting the branch or force pushes in a ruleset of their own, with nobody on that list.
- Replace an old branch protection rule that requires checks with a ruleset, since an app may not be able to bypass it.

## 5. Merge trib.yaml

Merge it the usual way. The watcher then checks `main` for the first time:

```sh
trib status      # each check, and where it runs
trib explain     # the output of what failed
trib doctor      # what is still in the way of landing
```

The first run often fails on something that only the workers lack. Mend that on a branch, and land it with `trib commit` and `trib land`.

## 6. Add the webhook

Without one, TRIB looks for new work every 10 seconds, and shows a changed pull request minutes later. In the repository's settings, add one:

| Setting | Value |
|---|---|
| Payload URL | `https://trib.example.com/p/two/hooks/forge`, with the project's name |
| Content type | `application/json` |
| Secret | the page's `TRIB_ADAPTER_GITHUB_WEBHOOK_SECRET` |
| Events | pushes, pull requests, pull request reviews, issue comments |

## 7. Leave merging to TRIB

Turn off **Allow auto-merge** in the repository's settings, and tell people and agents to use `trib land` and not the merge button. What
GitHub merges by itself lands without a check of the merged result.

The project is ready when `trib doctor` says that the forge lets the watcher land work and lists nothing in the way.

To take a project out again, remove it from `TRIB_PROJECTS`. Its tags and records stay in its repository.
