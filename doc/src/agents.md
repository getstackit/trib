# Coding agents

## From an agent

Any agent that can run shell commands can use trib. The bundled [Agent Skill](https://agentskills.io) tells it when to use
each command. Install it for yourself, from any directory:

```sh
trib agent install
```

This finds Claude Code and Codex by their folders in your home directory. If there are none yet, use `--format claude,codex`. After
updating trib, `--force` replaces the old copy and any edits in it.

For everybody on a project, `trib init` adds it to the repository for Claude Code, Codex, Gemini CLI and GitHub Copilot. For
another agent, put what `trib skill` prints where it looks for skills.

**Exit statuses.** Agents often have to end a command within a few minutes, so give `trib land` and `trib commit` a
`-wait 90s`:

| Status | Meaning | Next |
|---|---|---|
| 0 | it landed, or was handed over or committed | go on with other work |
| 1 | it was handed back, or a check failed | fix what the output says, and run it again |
| 2 | trib couldn't get an answer | the output says why |
| 3 | it is still queued, or the checks still run | run the same command again |

If the sandbox also ends what a command started, a check that takes longer than that never passes. Have the agent use
`git commit` there, and `trib land` to run the checks elsewhere.

**Sandboxes.** The agent has to be able to write to `.git` and reach your git server. Codex allows neither at first.

## Who made each change

trib notes which agent ran `trib commit`, `trib start` or `trib land`, and in which session, so that you can tell the work
of many apart:

```
Trib-Agent: codex session=0199a213-81c0-7800-8aa1-bbab2a035a53
```

It knows Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI and any agent that sets `AI_AGENT`. Set these to say more, or
to correct it:

| Variable | Meaning |
|---|---|
| `TRIB_AGENT` | the name of the agent, or `none` to leave agents out |
| `TRIB_SESSION` | what tells it apart from others like it |
| `TRIB_PERSON` | whom it works for, if it commits under a name of its own |

This is in the commit, for anyone who can read the repository, and nothing checks that it is true. On the page, **By person**
and **By session** group the work by it. `trib status -json` has it as `agents` and `person`.
