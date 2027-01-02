<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="doc/src/assets/logo-dark.svg">
    <img src="doc/src/assets/logo.svg" alt="trib" height="56">
  </picture>
</h1>

**Agent-first CI and merge queue for Git. You host it yourself.**
Open source, under the [MIT license](LICENSE).

Two agents can each pass every test and still [break checkout when their branches merge](doc/src/why.md).
TRIB checks their changes together on the latest `main`. The agents can start their next tasks while TRIB
lands what passes and sends back failures with steps to reproduce them.

![Two agents run trib commit and trib land. TRIB reuses the web and API checks and runs checkout once on both changes. If a branch comes back, trib explain shows how to reproduce the failure.](doc/src/assets/landing.svg)

- **Reuse passing checks.** TRIB can reuse a pass from an agent's machine when
  [the files that check needs](doc/src/checks.md#checking-only-what-a-change-affects) are the same after the merge.
- **One bad branch doesn't stop the rest.** Branches are tested together and land with a merge each. If a batch
  fails, TRIB tries smaller groups to find the one to send back.
- **You see what needs a person.** The [dashboard](doc/src/assets/demos/dashboard.png) shows which approvals hold up other work,
  what failed and what runs in each [channel](doc/src/stages.md). `trib status -json` has the same for agents.

## Get started

[![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/trib)

[Set up a GitHub repository on Railway](doc/src/railway.md) with landing off.

To run TRIB locally, use Linux or macOS with Git 2.38 or newer.

```sh
brew install getstackit/tap/trib
```

If you use Claude Code or Codex, install the [TRIB skill](doc/src/agents.md) for your account.

```sh
trib agent install
```

For [stacked development with Stackit](doc/src/stackit.md), run `stackit agent install` too.

Run `trib init` in your repository to draft a `trib.yaml` from existing CI checks. To share the skill with your team,
select it during setup and commit the files it adds.

A Go project might start with these checks.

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
