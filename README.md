<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="doc/src/assets/logo-dark.svg">
    <img src="doc/src/assets/logo.svg" alt="trib" height="56">
  </picture>
</h1>

**Agent-first CI and merge queue for Git. You host it yourself.**
Open source, under the [MIT license](LICENSE).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="doc/src/assets/demos/dashboard-dark.png">
  <img src="doc/src/assets/demos/dashboard.png" alt="The TRIB dashboard: work flows from in progress through the queue to production, and one review holds up two more changes">
</picture>

Your coding agents check their work, hand it over and start on the next thing.
TRIB tests it merged with the latest `main` and lands it, or sends it back with what the agent needs to fix it.

- **Checks don't run twice.** TRIB reuses a pass from an agent's machine as long as
  [the files that check needs](doc/src/checks.md#checking-only-what-a-change-affects) are the same after the merge.
- **One bad branch doesn't stop the rest.** Branches are tested together and land with a merge each. If a batch
  fails, TRIB tries smaller groups to find the one to send back.
- **You see what needs a person.** The dashboard shows which approvals hold up other work, what failed and what
  runs in each [channel](doc/src/stages.md). `trib status -json` has the same for agents.

## Get started

Use Linux or macOS with Git 2.38 or newer.

```sh
brew install getstackit/tap/trib
```

In your repository, `trib init` drafts a `trib.yaml` from the checks your CI already runs:

```yaml
checks:
  vet: go vet ./...
  test: go test ./...

stages:
  - name: fast
    checks: [vet, test]
```

Get it onto `main`, and run `trib watch -land` in a clone that may push there. Then, from your own clone:

```sh
git switch -c update-catalog
# Edit the catalog and stage the change with git add.
trib commit -m "Update the catalog"
trib land
```

**Before you connect a shared repository:** anyone who can push can claim that a check passed, and checks run code
from the repository. Read [who TRIB trusts](SECURITY.md). TRIB also
[deletes branches](doc/src/landing.md#branches-that-landed) an hour after they landed, unless you turn that off.

To try it without a remote, make [your first verified commit](doc/src/quickstart.md).
To run it alongside your CI first, [adopt it step by step](doc/src/adopt.md).

## Documentation

These are also at [getstackit.github.io/trib](https://getstackit.github.io/trib/), with search.

| To do this | Read |
| --- | --- |
| Find a command, see examples and handle exit statuses | [CLI reference](doc/src/cli.md) |
| Write `trib.yaml`, use mise, handle flaky tests | [Install and configure](doc/src/setup.md) |
| Say what a check needs and when a pass is reused | [Checks and evidence](doc/src/checks.md) |
| Queue work, land stacks, ask for approval | [Landing and approvals](doc/src/landing.md) |
| Have coding agents use TRIB | [Coding agents](doc/src/agents.md) |
| Promote to production, make a hotfix | [Stages and promotion](doc/src/stages.md), [releases](doc/src/releasing.md) |
| Use the dashboard, run a server and workers | [Monitoring](doc/src/monitoring.md), [Railway](doc/src/railway.md) |
| Find and fix what broke | [Recover from failures](doc/src/recovery.md) |
| Connect other tools | [Hooks](doc/src/hooks.md), [adapters](ADAPTERS.md), [events](EVENTS.md) |
| Update from an older version | [Release notes](RELEASES.md) |
| Work on TRIB itself | [Developing TRIB](doc/src/development.md), [AGENTS.md](AGENTS.md) |
