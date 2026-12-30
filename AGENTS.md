# Working on TRIB

## Land your work

Use `script/trib` wherever [the TRIB skill](skills/trib/SKILL.md) says `trib`. The skill has the workflow, and what to do when
something fails. What is particular to this repository:

- Work in a worktree of its own, and leave other agents' checkouts alone. A cloud session with its own checkout needs none. If
  `command -v stackit` finds something, use `stackit worktree create NAME --no-open --no-interactive`, go to
  `stackit worktree open NAME`, and run `stackit create BRANCH --no-interactive` before you edit. Else use `git worktree add`.
- Look at `script/trib status` first, for work on the same files.
- **Commit with `script/trib commit -wait 90s -m "..."`, also for follow-ups.** With `git commit`, landing has to run the checks again.
  If this machine can't run a check, say which one when you report.
- Split a feature so that each step can run in production by itself.
- Land what is ready without asking, unless you were told to hold it. `script/trib land` may push a branch under `trib/requests/`,
  even if you were told to push only to your own.
- Go on while work is in the queue. Look at `script/trib reconcile` once before you report, and say what is queued and what has landed.
- If the client needs something new from the watcher, land the watcher's part first, and wait until it is deployed.
- trib deploys staging by itself. A person promotes production.

If trib lacks something that you need, don't work around it. Build it if it is small, or say what is missing.

[Developing TRIB](doc/src/development.md) has the tools and tests.

## Write documents

Every line has to tell readers something that they need to do or decide. Leave out how trib works inside, what the page shows by
itself, and what another page says. If a check can enforce a rule, write the check and not the rule.

## Change how the page looks

`trib serve` shows each part of the page with made-up data at `/components/`, and the whole page at
`/components/whole.html?state=busy`. The page of `trib host` is at `/page/components/projects.html?state=busy`. Look at what you
changed there in light, dark and at phone width.

`script/trib check page` runs the page's tests on what is staged, and `script/trib commit` reuses that. `node --test
internal/ui/test/*.test.mjs` is quicker, for what the page works out. Add `?check` to an address to see what breaks a rule there.

| To add | Put it in |
| --- | --- |
| A part that several views draw | `internal/ui/web/parts/`, with its styles beside it |
| A state of a part | `components/examples/`, with data in `components/samples/`. No test notices a state without an example |
| A view, such as what is behind a dial | `views/`, and a line in `views.js` |
| Other styles | A file in `styles/`, with what a phone or a wide screen needs. In `page.css`, a later file wins |
| A choice | A plain `<select>` in a `pick`. What opens above the page has the class `pop` |

The tests measure contrast, gaps, colors, and what is cut off or touches. These need your eye:

- **Contrast.** What people look for is large, bold or black, and what is said about it is small and gray. Blue is what is queued or
  running, or can be pressed. Words are red only for what is broken now. What failed and is over has a red dot and plain words.
- **Repetition.** A line is a dot, a title, and who and what happened, in every list. Draw it with `parts/line.js`. Work is a dot, and an
  event has an icon that says the same as the words beside it.
- **Alignment.** Dots, text and times are at the same places in every list.
- **Positioning.** What belongs together is closer than what doesn't. The gaps have names in `styles/names.css`.
