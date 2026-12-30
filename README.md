<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="doc/src/assets/logo-dark.svg">
    <img src="doc/src/assets/logo.svg" alt="trib" height="56">
  </picture>
</h1>

**Agent-first CI and merge queue for Git. You host it yourself.**
Open source, under the [MIT license](LICENSE).

[Why TRIB?](https://getstackit.github.io/trib/why/) · [Quickstart](https://getstackit.github.io/trib/quickstart/) · [Adopt TRIB](https://getstackit.github.io/trib/adopt/) · [Documentation](https://getstackit.github.io/trib/) · [CLI reference](https://getstackit.github.io/trib/cli/)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="doc/src/assets/demos/dashboard-dark.png">
  <img src="doc/src/assets/demos/dashboard.png" alt="The TRIB dashboard: work flows from in progress through the queue to production, and one review holds up two more changes">
</picture>

Your coding agents check their work, hand it over and start on the next thing.
TRIB lands it, or sends it back with what the agent needs to fix it.

Several agents finish at once. Each branch passes its tests. Will the
changes work together on the latest `main`?

TRIB tests the proposed merge. When the [inputs match](doc/src/checks.md#checking-only-what-a-change-affects),
it can reuse a passing web check from one commit and an API check from
another, then run the integration test once on the combined files.
Each branch gets its own merge. If the batch fails, TRIB tries smaller
groups to isolate the problem so other work can land.

- **Agents keep working while CI runs.** They [hand over a branch](doc/src/landing.md#landing-work) with
  `trib land` and start the next one. Exit codes and `trib explain` say what to do if
  work comes back, and `trib init` adds a [skill](doc/src/agents.md). TRIB tracks dependencies between
  [stacked branches](doc/src/landing.md#landing-each-branch-separately).
- **See what needs a person.** The [dashboard](doc/src/monitoring.md#seeing-whats-happening) shows
  which approvals block other changes, what failed and which workers are busy.
  Agents can read the same state with `trib status -json`.
- **Decide what to release.** Git tags record which commits passed each
  [stage](doc/src/stages.md) and which ones are running. Preview the
  changes and their evidence with `trib promote production` before deploying.

TRIB uses its own [queue and checks](trib.yaml) to land changes to this repository.

## Get started

Use Linux or macOS with Git 2.38 or newer.

```sh
brew install getstackit/tap/trib
```

To follow development instead, run `go install github.com/getstackit/trib@main`.

In your repository, `trib init` drafts a `trib.yaml` from the checks your CI already runs.
A small one looks like this:

```yaml
checks:
  vet: go vet ./...
  test: go test ./...

stages:
  - name: fast
    checks: [vet, test]
```

Review the draft and get it onto `main`. Then run `trib watch -land` in a dedicated clone that may push there.
From your own clone, check and hand over a change:

```sh
git switch -c update-catalog
# Edit the catalog and stage the change with git add.
trib commit -m "Update the catalog"
trib land
trib status
```

Anyone who can push can claim that a check passed, and checks run code from the repository. Read
[who TRIB trusts](SECURITY.md) before you connect a shared one. The watcher also
[deletes branches](doc/src/landing.md#branches-that-landed) an hour after they landed, unless you turn that off.

New to TRIB? Make [your first verified commit](doc/src/quickstart.md) without a remote or a server.
Already have CI? [Adopt TRIB step by step](doc/src/adopt.md) alongside it.

## Documentation

| To do this | Read |
| --- | --- |
| Install TRIB, write `trib.yaml`, use mise, handle flaky tests | [Install and configure](doc/src/setup.md) |
| Choose what each check needs and when a pass is reused | [Checks and evidence](doc/src/checks.md) |
| Queue work, land stacks, ask for approval | [Landing and approvals](doc/src/landing.md) |
| Have coding agents use TRIB | [Coding agents](doc/src/agents.md) |
| Promote to staging and production, make a hotfix | [Stages and promotion](doc/src/stages.md), [releases](doc/src/releasing.md) |
| Use the dashboard, run a server and workers | [Monitoring](doc/src/monitoring.md), [Railway](doc/src/railway.md) |
| Find and fix what broke | [Recover from failures](doc/src/recovery.md) |
| Run something of yours when things happen | [Hooks](doc/src/hooks.md) |
| Connect other tools or read the event log | [Adapters](ADAPTERS.md), [events](EVENTS.md) |
| Update from an older version | [Release notes](RELEASES.md) |

The same pages are at [getstackit.github.io/trib](https://getstackit.github.io/trib/), with search.

## Contributing

[Developing TRIB](doc/src/development.md) has the setup, the tests and the simulator.
[AGENTS.md](AGENTS.md) describes how work gets landed here, for people and agents.
