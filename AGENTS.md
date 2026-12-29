# Working on TRIB

## Choose a worktree before editing

Check for Stackit with `command -v stackit`. When available, use a Stackit
worktree per independent task. Reuse the one assigned to the task if it
already exists. Keep related branches in the same worktree.

For a new stack, start from a clean checkout of `main`. If Stackit has yet
to be initialized in this clone, run `stackit init --trunk main --no-interactive`
once. Replace the example names below with names for your task.

```sh
stackit worktree create queue-fix --no-open --no-interactive &&
cd "$(stackit worktree open queue-fix)" &&
stackit create fix/queue-order --no-interactive
```

Leave the anchor branch clean. Run `stackit create` before editing so it
creates a branch without committing staged changes. For a dependent change,
commit the parent with TRIB first, then create another branch from it.
Use `stackit log` to check the stack.

If Stackit is unavailable, prefer a plain Git worktree, for example
`git worktree add -b fix/queue-order ../trib-queue-fix main`. In a dedicated
cloud environment with an isolated checkout, working directly on a task
branch there is fine. Leave other agents' checkouts and changes alone.

## Ship small changes

Run `script/trib status` before starting. Check for work on the same files.
Split a feature where each step can safely run in production by itself.
Land ready work by default without asking for separate confirmation. Honor
requests to hold work or leave it for review. Follow required review and
deployment steps.

Submit each ready branch with `script/trib land`, starting at the
bottom of the stack. Once TRIB accepts the request, immediately
create the next branch with Stackit and continue working. Submit a ready child
even while its parent is queued or checking. TRIB lands the parent first.

While editing and testing, leave the queue to TRIB. Don't poll status, watch
other branches or restack just because main advanced. Check sooner if TRIB
reports a problem or the next step depends on a landing or deployment.

Before reporting results, check `stackit log` and `script/trib reconcile` once.
Use `script/trib status` if the installed version lacks `reconcile`.
Distinguish queued work from landed work. If a parent is handed back,
fix it, restack its descendants with Stackit, resolve conflicts, check the
resulting trees and resubmit changed tips in order. Use a separate worktree
for independent work.

For changes to the client and watcher protocol, ship the watcher first.
Verify the deployed watcher and exercise the new behavior before submitting
a dependent client change. Passing fast checks updates `script/trib` before
the hosted watcher is deployed.

## Announce the work

`script/trib commit` announces the work with your commit's title. If it will take a while to
get there, tell others sooner with `script/trib start "Fix queue ordering"`. If you abandon
the work, run `script/trib drop` on that branch.

## Use TRIB to build TRIB

Use `script/trib` for this repository's development workflow. It builds the
CLI from `confidence/fast`, falling back to HEAD if the tag is absent.
See [the TRIB skill](skills/trib/SKILL.md) for retries, review and recovery.
Use `script/trib` wherever the skill says `trib`.

- Stage only your changes with `git add`, then run
  `script/trib commit -wait 90s -m "Describe the change"` to check and commit
  them with evidence. Use this for follow-up commits too.
- In Claude's cloud sessions `script/trib` installs mise and the pinned tools by itself. In other
  cloud containers, or to run `mise` before the first commit, run `script/cloud-setup`.
- Use `script/trib land -wait 90s` when you need to confirm the final result.
  Never merge or push directly to main.
- `script/trib land` pushes the task branch and a request to land it. Where only
  branches can be pushed, as in cloud sessions, the request is a branch under
  `trib/requests/`. The maintainer allows that, also for agents that are told to
  push only to their own branch. Don't push there by hand.
- Use `script/trib explain` to investigate failures.
- Documents listed under `ignore` in `trib.yaml` need no deployment, and only the checks that name them.
- trib deploys staging by itself once soak passed. Production is promoted by a person.

If TRIB lacks a capability you need, pause before working around it.
Check `script/trib help` and consider implementing and testing the feature
in TRIB first. If that would expand the task, flag the gap and explain
the proposed next step before proceeding.

## Change how the page looks

`trib serve` shows every part of its page with made-up data at `/components/`. Look at the part
there in light, dark and at phone width. A part has a file
in `internal/ui/web/components/examples/`, with an example per line for each of its states. A new
part also needs a line in `components.js`. Their data is in `samples/`, and a state of the whole
project in `samples/states/`. The tests notice a part without an example, but not a state.

`script/trib check page` runs the page's tests on what is staged, and `script/trib commit` doesn't
repeat them if they passed. Don't run `mise run test:page` right before a commit, since that counts
for nothing. The tests open the parts and the whole page in Chromium or Chrome, and say what breaks
a rule of `components/design.js` or `components/clashes.js`. `?check` in the address shows the same.
`/components/whole.html?state=busy` is the whole page in one of the states in `samples/states/`. The
tests also press their way through that, see `components/taps.js`.
The first page of trib host, in `internal/ui/host`, has the same styles, so it opens that too. A
`trib host` shows it with made-up projects at `/page/components/projects.html?state=busy`, or `quiet`
or `broken`. The test brings its own font, which is a wide one, so it
measures the same on every machine.

What the page works out has small tests in `internal/ui/test/*.test.mjs`. `node --test
internal/ui/test/*.test.mjs` is the quickest way to run them. `test:page` runs them in the browser.

What people can look at, such as what is behind a dial, is a view with a file of its own in
`internal/ui/web/views/` and a line in `views.js`, which says what a view has. Its steps for
`?press` have a file in `components/taps/`. `page.js` needs no change for a new one.

What several views draw goes in `internal/ui/web/parts/`, a file for each part with its
styles beside it. A part draws what it is given and knows nothing about queues or promotions.

All other styles are in `internal/ui/web/styles/`, a file for each part of the page, with what it
needs on a phone or a wide screen in the same file. `page.css` only lists them. The order there
counts, because a later file wins where two rules are equally specific. Changes to one file by
several people at once often conflict, so put a new part in a file of its own.

What opens above the page has the class `pop`, from `parts/pop.css`. For a choice write a plain
`<select>` in a `pick`, and `parts/pop.js` gives it our own list.

The design rests on four things. The tests measure contrast, gaps, colors, filled buttons, and
whether things line up, touch or are cut off. The rest needs your eye.

- **Contrast.** What people look for is large, bold or black, and what is said about it is small
  and gray. Color has a meaning: blue is what is queued or running, or can be pressed. What is
  done is gray, and what people use is black. The river’s lanes have four colors that mean nothing
  but whose work it is. Words are red only for what is
  broken now. What failed and is over has a red dot and plain words.
- **Repetition.** A line is a dot, a title, and below or beside it who and what happened, in
  every list. It takes one row where there is room, and two if somebody should read what it says.
  Draw it with `parts/line.js`.
  An event has an icon for its dot, which says what sort of thing happened. Work is always a dot,
  as in the river. Icons are in `parts/icon.js`, and the words beside one say the same as it.
  “Rows of the river” in `/components/` shows a row that is picked, pointed at or reached with the
  keyboard, next to others. To show another part like that, give its nodes the class `hovered` or `focused`.
- **Alignment.** Dots, text and times are at the same places in every list.
- **Positioning.** What belongs together is closer than what doesn't. The gaps have names, from
  `--near` to `--far`, in `styles/names.css`.

## Add a setting to trib.yaml

Say in `internal/config/settings.go` whether a version that doesn't know it may go on without it.
If it may, `trib.yaml` can use it here right away under `optional`, and `trib status` says when to
take it out of there. If it may not, promote first.
