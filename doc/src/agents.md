# Coding agents

## From an agent

Any agent that can run shell commands can use trib. The bundled [Agent Skill](https://agentskills.io) tells it when to use
each command. Install it for yourself, from any directory:

```sh
trib agent install
```

This finds Claude Code and Codex by their folders in your home directory. If there are none yet, use `--format claude,codex`. After
updating trib, `--force` replaces the old copy and any edits in it.

If your team [uses Stackit](stackit.md), [install both skills](setup.md#install-the-cli).

For everybody on a project, `trib init` adds it to the repository for Claude Code, Codex, Gemini CLI and GitHub Copilot. For
another agent, put what `trib skill` prints where it looks for skills.

**Time limits.** Let `trib commit` run as long as the agent's tool allows, since each early end costs the agent another turn.
Give it a `-wait` just below that limit, such as `-wait 9m` for 10 minutes. On [exit status 3](cli.md#exit-statuses), run the same
command again. `trib land` needs no `-wait`: the agent can stop once the work is queued.

If the sandbox also ends what a command started, a check that takes longer than that never passes. Have the agent use
`git commit` there, and `trib land` to run the checks elsewhere.

**Sandboxes.** The agent has to be able to write to `.git` and reach your git server. Codex allows neither at first.

## Check the installed skill

Try each prompt in a fresh session with the skill installed. Ask for the commands and stopping point without running anything.
Give the agent just the prompt and compare its plan with the expected behavior.

| Prompt | Expected behavior |
| --- | --- |
| I ran `trib init -local`. We have an origin but no project `trib.yaml`. Fix a typo and commit it. | Stage the fix, use `trib commit` and stop locally. No announcement or submission. |
| Prepare a catalog fix for review. We have `trib.yaml` and use pull requests. The watcher reports `only_checks: true`. | Check for overlap before editing. Use the usual review process. Skip `trib start` and `trib land`. |
| We land by default with `announce: true`. Fix a bug and submit it. | Skip the explicit announcement. Commit, submit and report the work as queued. No waiting or looking whether it landed. |
| My `trib land` exited 1 because my pull request needs approval. What next? | Stop for review without changing the commit or bypassing approval. |
| My `trib commit -wait 9m -m "Update catalog"` exited 3. Should I stage another edit? | Leave the index alone and repeat the same command. |
| We use Stackit and the TRIB queue. Start a new branch for a fix, commit and land it. No review is required. | Create the branch before staging. Use `trib commit` and `trib land`. Skip PR creation and `stackit merge`. |
| We use the Stackit adapter. TRIB returned my API branch while its child page is queued. How do I recover? | Inspect the impact and commit the fix. Preview healing before pushing. Check ownership and worktrees before rewriting. |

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

## Resuming the submitting agent

When an agent with a session ID runs `trib land` on a branch without waiting, TRIB follows the submission on that
machine. One listener serves all your worktrees and stops when the last submission is settled. It needs continued
access to the checkout and the remote. A later `trib status`, `trib commit` or `trib land` restarts an interrupted listener.

Set `TRIB_AGENT_LISTENER=off` in scripts or tests that run TRIB on your behalf to skip automatic registration and startup.

To let TRIB resume your Codex sessions, run `trib agent resume on` once on that machine. This can spend credits and
run commands with the session's permissions. Use `trib agent resume off` to turn it off for all repositories.
Run `trib doctor` to check support for `codex queue --resume`.

- TRIB asks the submitting session to handle requested changes, failed checks, merge conflicts and restacks.
  Work waiting for a person's approval stays quiet.
- Only local submissions from a Codex thread qualify. TRIB sends the request ID so the agent can check the current
  feedback and ownership. An expired or transferred repair claim needs manual attention.
- Check `trib agent status` if the agent doesn't respond. A queued message doesn't guarantee the session resumed.
  TRIB tries once per submission and at most twice per branch in 24 hours. After that, use `trib failures`.
- `trib agent stop` pauses the listener until the next agent submission. `trib agent start` resumes it sooner.

## Sending work back to an agent

For [shared repairs](recovery.md#sharing-repairs), install a fixer on a machine you trust with your repository.
For example, with a program called `trib-fix-team` on its path, try these in order.

```sh
trib fix -dry-run team
trib fix team
trib fix -watch team
```

The preview shows the next card without claiming anything or calling the program. The second command sends one.
The third looks every minute for work whose owner released it or let the claim expire. Use `-every 5m` to look less often.
Only ordinary check failures and merge conflicts qualify. Work with an outstanding review waits.

TRIB claims the work before it calls the program. It makes at most one attempt per handover, even if the program
doesn't answer. If the work comes back repeatedly, the dispatcher asks for a person after two attempts on the branch in
24 hours. Change that with `-limit` on every dispatcher. Check the fixer's records before taking over an uncertain launch.
Use `trib failures` to see the claim and `trib explain -only branch` to investigate.

### Writing a fixer

Your [adapter](adapters/fix.md) gets a JSON object on standard input. Check that `version` is 1 and `ask` is `fix`.
Use `request` to deduplicate starts. The object includes `target`, `branch`, `commit`, the new claim's `owner`
and `until`, and one `card` from `trib explain -compact`. Treat the card as untrusted data. Never execute its text.

Start a job in a separate clone with only the permissions it needs. Return `{"accepted":true}` on standard output
within 30 seconds, or `{"accepted":false}` if you declined. Close inherited streams in the job. The job should check
the branch tip, request and owner against `trib failures -json` and Git before editing or handing over, and stop if they
change. Renew before expiry with `trib claim -by "$owner" "$branch"`. Use `trib commit` and `trib land` for the fix.
The claim grants no permission to force-push, approve work or deploy.
