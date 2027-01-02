# Working on TRIB

## Land your work

Use `script/trib` wherever [the TRIB skill](skills/trib/SKILL.md) says `trib`. The skill has the workflow, and what to do when
something fails. What is particular to this repository:

- Work in a worktree of its own, and leave other agents' checkouts alone. A cloud session with its own checkout needs none. If
  `command -v stackit` finds something, use `stackit worktree create NAME --no-open --no-interactive`, go to
  `stackit worktree open NAME`, and run `stackit create BRANCH --no-interactive` before you edit. Else use `git worktree add`.
- Look at `script/trib status` first, for work on the same files.
- **Commit with `script/trib commit -wait 9m -m "..."`, also for follow-ups,** and give your tool the 10 minutes that this can take.
  With `git commit`, landing has to run the checks again.
  If this machine can't run a check, say which one when you report.
- Split a feature so that each step can run in production by itself.
- Land what is ready without asking, unless you were told to hold it. `script/trib land` may push a branch under `trib/requests/`,
  even if you were told to push only to your own.
- Once `script/trib land` says that work is queued, you are done with it. Report it as queued. Don't wait or check whether it landed,
  unless your next step needs it on main.
- If the client needs something new from the watcher, land the watcher's part first, and wait until it is deployed.
- trib deploys staging by itself. A person promotes production.

If trib lacks something that you need, don't work around it. Build it if it is small, or say what is missing.

The docs are in this checkout, so read them here and not on the docs site. Where the skill links to `…/trib/stages/index.md`, open
`doc/src/stages.md`. Adapters and events are in [ADAPTERS.md](ADAPTERS.md) and [EVENTS.md](EVENTS.md). Read these when you need them:

- [Developing TRIB](doc/src/development.md) has the tools and tests.
- [Maintaining formal verification](doc/src/formal.md), when changing a protocol or fixing a race.
- [Changing how the page looks](doc/src/development.md#changing-how-the-page-looks), before you touch `internal/ui`.

## Write documents

- **Explain things in [`doc/src`](doc/README.md),** and only once. In files for agents, such as this one and the skill, link to
  the page: to its file here, and to the docs site only in the skill, which other projects copy. Keep only what an agent has to know before it would look anything up.
- Every line has to tell readers something that they need to do or decide. Leave out how trib works inside, and what the page shows by itself.
- If a check can enforce a rule, write the check and not the rule.
