# Add a project to a running TRIB

One watcher and one pool of workers can look after several repositories. This is
the order that adds one more without holding up the others. If you have no watcher
yet, start with [adopting TRIB](adopt.md) and [several projects](monitoring.md#several-projects).

The people of all these projects have to trust each other, because their checks
run on the same machines.

## 1. Let the watcher's GitHub App in

In the settings of the app that the watcher logs in with, choose **Install App**
and add the repository. A private app can only be installed on repositories of the
account that owns it.

If the page asks people to sign in with GitHub, install the sign-in app on the
repository too. Otherwise nobody sees the project.

## 2. Name the project

Add it to `TRIB_PROJECTS` for the watcher and for the page, in the same order.

```sh
TRIB_PROJECTS="one=https://github.com/you/one.git two=https://github.com/you/two.git"
```

Keep the first project first. Links without a project's name lead to it, and it is
the only one that adapters can deploy.

Nothing happens to the new repository yet. The watcher says that there is no
`trib.yaml` on its main branch and waits for one.

## 3. Write trib.yaml on a branch

`trib init -dry-run` drafts it from the project's CI. The workers are shared and may
have less memory than your CI, so look at these before you merge the draft.

- **Tools.** The workers have none of the project's tools. Pin them in `mise.toml`,
  and the worker installs what a check needs. A database works as well, for example
  with `"conda:postgresql"`.
- **Memory.** Try the heaviest check alone and look at what it uses, which
  `trib check` prints. A linter for Go can take 2 GB. `GOMEMLIMIT=1GiB GOGC=50` in front of
  the command roughly halves that, and it gets slower.
- **Time limits.** The first run on a worker starts with empty caches and shares the
  CPUs with other checks. Expect several times what it takes on your machine, and
  raise limits that are inside a command, such as `golangci-lint run --timeout`.
- **What the machine provides.** The user that runs checks has no Git identity and no
  accounts. A test that commits has to bring a name and an email address.

Commit it and look at the checks once:

```sh
git add trib.yaml
trib check
```

If the repository keeps a copy of TRIB's skill, or pins TRIB in `mise.toml`, use the
version that the watcher runs, or an older one.

## 4. Let the app land work

GitHub refuses a push to a protected branch unless the app may bypass the rule. Look
in **Settings**, under **Rulesets** and **Branches**, for anything that covers `main`.

- Put rules that require checks or pull requests in a ruleset, with the watcher's app
  on its **bypass list**.
- Put rules against deleting the branch or pushing over its history in a ruleset of
  their own, with nobody on the bypass list. TRIB needs neither.
- An old branch protection rule can require checks without a way for an app to bypass
  that. Replace it with a ruleset, and delete it afterwards.

## 5. Merge trib.yaml

Merge it the usual way. The watcher sees the push and checks `main` for the first
time. Have a look at how that goes:

```sh
trib status      # each check, and where it runs
trib explain     # the output of what failed
trib doctor      # what is still in the way of landing
```

The first run often fails on something that only the workers lack. Mend that on a
branch, run `trib commit` and `trib land`, and you have your first landing.

## 6. Add the webhook

Without one, TRIB looks for new work every 10 seconds and shows a changed pull request
minutes later. In the repository's settings, add a webhook:

| Setting | Value |
|---|---|
| Payload URL | `https://trib.example.com/p/two/hooks/forge`, with the project's name |
| Content type | `application/json` |
| Secret | the page's `TRIB_ADAPTER_GITHUB_WEBHOOK_SECRET` |
| Events | pushes, pull requests, pull request reviews, issue comments |

## 7. Leave merging to TRIB

Turn off **Allow auto-merge** in the repository's settings, and tell people and agents to use
`trib land` instead of the merge button. What GitHub merges by itself goes around the
queue, so it lands without a check of the merged result.

## Check it once more

Run `trib doctor` in a clone. The project is ready when it says that the forge lets the
watcher land work and lists nothing in the way. It also shows the slowest checks where
work lands. If one takes far longer than the rest, split it, since every landing waits
for it.

To take a project out again, remove it from `TRIB_PROJECTS`. Its tags and records stay in its repository.
