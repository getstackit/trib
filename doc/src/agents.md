# Coding agents

### From an agent

Any agent that can run shell commands can use trib, and `trib help` is all it needs to read.
The bundled [Agent Skill](https://agentskills.io) tells it when to use each command.
To install the skill for your user account, run this from any directory.

```sh
trib agent install
```

TRIB looks for `~/.claude` and `~/.codex` and writes `skills/trib/SKILL.md` under each
directory it finds. To choose an agent or install before either directory exists, use
`trib agent install --format codex` or `--format claude`. For both, use
`--format claude,codex` or repeat `--format`. After updating trib, add `--force` to
replace a copy that differs, including any local edits.

To share the skill with a project, `trib init` adds it under `.agents/skills/trib`
for Codex, Gemini CLI and GitHub Copilot, and `.claude/skills/trib` for Claude Code.
It leaves existing files alone. `trib skill` prints the bundled copy for other locations.

Most agents stop a command that runs for too long, often after a few minutes. So have
them run `trib land`, which returns once the work is handed over, or `trib land -wait 90s` to
get an answer too. The exit status says how it went:

| Status | Meaning | Next |
|---|---|---|
| 0 | it was handed over, or with `-wait`, it landed | go on with other work |
| 1 | it was handed back, or a check failed | fix what the output says, and run it again |
| 2 | trib couldn't get an answer | the output says why |
| 3 | it is still queued | run the same command again |

If the agent's sandbox stops the command anyway, nothing is lost: the work stays queued.
`trib commit -wait 90s` works the same way, with the same statuses: 3 means that the checks
are still running. If the sandbox also ends whatever the command started, checks that passed
still count, but one that takes longer than a command may run never passes. Have the agent
use `git commit` there, and `trib land` to get the answer.

Cloud machines often start from a shallow clone. trib needs the history to tell what has landed,
so its first command there fetches the rest.

An agent has to be able to write to `.git` and reach your git server. Some sandboxes allow
neither at first. Codex keeps `.git` read-only and the network off, for example. trib
doesn't need a home directory it can write to, though checks start from nothing without one.

### Who made each change

When a coding agent runs `trib commit`, `trib start` or `trib land`, trib notes which agent it
is and in which session, so that the work of many can be told apart even if they all commit
under one name:

```
Trib-Agent: codex session=0199a213-81c0-7800-8aa1-bbab2a035a53
```

trib knows Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI and others by the variables
they set, and any that sets `AI_AGENT`. Not all of them give their session. Without an agent,
nothing is added, and the work lands just the same. These variables say more, or correct it:

| Variable | Meaning |
|---|---|
| `TRIB_AGENT` | the name of the agent, or `none` to leave agents out |
| `TRIB_SESSION` | what tells it apart from others like it |
| `TRIB_PERSON` | whom it works for, if it commits under a name of its own |

In `trib status -json`, commits, branches and requests have them as `agents`, the latest
first, and `person`, which is the author unless `TRIB_PERSON` said otherwise. Commits made with
`git commit` don't name an agent, so work with only those gets the one that announced it or
handed it over. The merge that lands work repeats them. Like all of a commit, they are there
for anyone who can read the repository. Nothing checks that they are true.

On the dashboard, choose **By person**, **By session** or **By folder** above the river. The river
then has a lane for each of them with work on its way, down to what is queued, and the lists are
grouped the same way. trib checks and lands work of several together, so the lanes join there, and
the color of a dot says whose it is. The number above a lane is the one in the list. The lane with a
**+** has work that belongs to several. With more than five, four have a lane: those that you
opened, that failed or that have the most work. The others share one. What failed, hotfixes and
prioritized work keep their own colors. Beside work on its way, the list has what each person or
session landed. A session goes by the title of its latest work. Pick a lane or open a group to see
its work, and to make it stand out in the river. If a tool supplied no session ID, its work appears together under the tool’s name with
“session unknown”.
