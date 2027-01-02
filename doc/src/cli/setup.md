# Set up TRIB and its integrations

## trib init

Run [`trib init` in a terminal](../setup.md#configure-your-project) for guided setup. Use Esc to go back or
Ctrl+C to cancel. Use `trib init -plain` for line prompts.
To preview project files without answering questions, run

```sh
trib init -dry-run
```

With redirected input or output, `trib init` writes missing project files without prompting. Use `-interactive=false`
for the same behavior in a terminal. [`-local`](../adopt.md#try-checks-on-your-own), `-shared` and
[the mise flags](../setup.md#projects-using-mise) also skip prompts unless you add `-interactive`. A dry run never prompts.

## trib doctor

Check whether this clone is ready to submit work. Look for problems with `trib.yaml`, Git hooks, branch protection
and the watcher before [turning on the queue](../setup.md#turn-on-the-merge-queue).

```sh
trib doctor
```

This doesn't run your tests. Use [`trib check`](branches.md#trib-check) to try them on your staged files.

## trib guard

Run `trib guard -commit-only on` to check staged files on `git commit`, even with private checks. This leaves pushes alone.
Undo it with `trib guard -commit-only off`.

Run `trib guard` to see which hooks are active. To check staged files on `git commit` and refuse a direct push to
the target in this clone, put the flags before `on`.

```sh
trib guard -checks on
```

Use `trib guard off` to remove TRIB's hooks. If another tool manages them, [add the individual hooks](../landing.md#using-git-commit)
to that tool instead.

## trib agent install

Install the bundled [skill](../agents.md) for your own account. Choose the tools explicitly to install it before
their home directories exist.

```sh
trib agent install --format claude,codex
```

Without `--format` TRIB looks for existing Claude Code and Codex directories. Save any local edits before using `--force`.

See [Resuming the submitting agent](../agents.md#resuming-the-submitting-agent) for `trib agent status`,
`trib agent resume`, `trib agent stop` and `trib agent start`.

## trib skill

Print the installed CLI's instructions for coding agents. To use them with a different agent, save the output
where it looks for skills.

```sh
trib skill
```

## trib version

Identify the release or commit you're running before reporting a problem.

```sh
trib version
trib help commit
```

If a documented option is missing from the installed command's help, check [which build you installed](../setup.md#install-the-cli).

## trib adapter check

Test an [adapter](../adapters.md) with the credentials and tools available in this shell. For example, check
whether the GitHub forge adapter can read the project.

```sh
trib adapter check forge github
```

Put flags **after** the kind and name. For a deploy adapter, `trib adapter check deploy railway -stage staging`
asks about a single stage without deploying it.

## trib hook risk

Try a [risk hook](../hooks.md#saying-how-risky-work-is) against a branch before enabling it for the queue.
This runs the hook locally. Use a program you trust.

```sh
trib hook risk -use ./trib-hook-codeowners \
  -queued agent cart
```

Add `-approved ann` to compare the decision after a simulated review. This records no approval.
